// Package bundle assembles the OCM Common Transport Format (CTF) inputs for a
// schema release: the JCS-serialized Schema Release Manifest, the release-content
// directory tree, and the OCM component-constructor.yaml.
//
// This is the publisher's packaging step. The ocm CLI consumes these inputs to
// build, sign, and push the signed component version to GHCR. The bundle is a
// build artifact, never committed.
//
// The content layout is driven by the manifest's bundlePath values, not by a
// directory walk, so release-content holds exactly the files the manifest names:
// every bundlePath resolves to exactly one regular file, and no file is present
// without a bundlePath. This is the Schema Release Importer SDD content rule.
package bundle

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/operational-context-graph/data-schemas/tools/internal/release"
	"github.com/operational-context-graph/data-schemas/tools/pkg/artifact"
	"github.com/operational-context-graph/data-schemas/tools/pkg/convert"
	"github.com/operational-context-graph/data-schemas/tools/pkg/digest"
)

const (
	manifestFileName    = "schema-release-manifest.json"
	constructorFileName = "component-constructor.yaml"
	contentDirName      = "release-content"

	// DefaultComponent is the OCM component name. The OCI location it is pushed
	// to (ghcr.io) is a separate transfer target. The real name is a team
	// handshake item; override with --component.
	DefaultComponent = "operational-context-graph/ocg-schema-release"
	// DefaultProvider is the OCM component provider name.
	DefaultProvider = "operational-context-graph"

	// fileMode and dirMode satisfy gosec G306 (files <=0600) and G301 (dirs
	// <=0750). The bundle output is a build artifact written and read by its
	// owner; this matches the generate package's 0o600/0o750.
	fileMode = 0o600
	dirMode  = 0o750
)

// Options are the bundle inputs the publisher supplies.
type Options struct {
	Root           string         // artifacts directory
	OutDir         string         // bundle output directory
	LedgerPath     string         // committed revision ledger (releases/revisions.json)
	SchemaVersion  string         // MAJOR.MINOR.PATCH; equals the component version
	Source         release.Source // release git source
	RegistryOrigin string         // base for canonicalUri (placeholder host OK)
	Component      string         // OCM component name (default DefaultComponent)
	Provider       string         // OCM provider name (default DefaultProvider)
	FormatSchemaID string         // $schema of the manifest format
}

// Result reports what the bundle wrote.
type Result struct {
	ManifestPath    string
	ConstructorPath string
	ContentDir      string
	LedgerPath      string   // the revision ledger written back (commit this)
	Files           []string // release-content files written, bundlePath order
}

// Build assembles the CTF inputs into Options.OutDir. It writes the JCS manifest
// before anything else (the SDD requires the manifest be written before the
// constructor runs), then the release-content tree, then the constructor. It
// loads the revision ledger, assigns revisions through it, and writes the
// updated ledger back to LedgerPath for the operator to commit.
func Build(opts Options) (Result, error) {
	if opts.Component == "" {
		opts.Component = DefaultComponent
	}
	if opts.Provider == "" {
		opts.Provider = DefaultProvider
	}

	ledger, err := release.LoadLedger(opts.LedgerPath)
	if err != nil {
		return Result{}, err
	}

	in, err := release.Build(opts.Root, opts.SchemaVersion, opts.Source)
	if err != nil {
		return Result{}, err
	}
	manifest, err := release.BuildManifest(in, release.ManifestOptions{
		SchemaVersion:  opts.SchemaVersion,
		Source:         opts.Source,
		RegistryOrigin: opts.RegistryOrigin,
		FormatSchemaID: opts.FormatSchemaID,
		Ledger:         ledger,
	})
	if err != nil {
		return Result{}, err
	}

	// Re-derive the exact bytes for every bundlePath. The map is the content the
	// manifest descriptors commit to; the manifest is the authority on which
	// paths must exist and their digest/size. Source-mapping descriptors are bound
	// to the release's resolved revisions here, so the bytes carry the selector the
	// schema-artifacts parser requires; the manifest payload descriptor is then
	// pointed at these exact bound bytes.
	//
	// TODO(unify-build-reads): a Build makes two passes over the artifact tree:
	// release.Build above reads every program file to build the manifest, and
	// contentBytes reads them again to ship their bytes. Each pass reads a program
	// once (ResolvePrograms), but the two passes do not share the read, so a
	// program file is read twice per release. This is safe today: both passes read
	// the same checkout in the same process with no writer between them, so the
	// bytes and digests agree. Decide whether to thread the resolved programs from
	// release.Build through to contentBytes (one read per build), or to keep the
	// manifest and content passes decoupled and accept the second read. Weigh the
	// cross-package plumbing against the benefit before changing it.
	content, err := contentBytes(opts.Root, release.SchemaRevisions(manifest))
	if err != nil {
		return Result{}, err
	}

	// Record each source-mapping payload descriptor against the bound bytes the
	// bundle ships, so the manifest payload digest equals the content digest by
	// construction and the manifest round-trips through the schema-artifacts
	// validator.
	if err = bindMappingPayloads(&manifest, content); err != nil {
		return Result{}, err
	}

	// Release-time validation via the schema-artifacts validators: every artifact's
	// identity, canonicalUri, and byte integrity, and every source mapping's
	// resolution against the selected schemas. An initial release also validates the
	// full manifest closure. The content map supplies the exact bytes behind every
	// descriptor.
	if err = release.Validate(manifest, opts.RegistryOrigin, content); err != nil {
		return Result{}, fmt.Errorf("release validation: %w", err)
	}

	manifestJCS, err := manifest.JCS()
	if err != nil {
		return Result{}, err
	}

	if err = os.MkdirAll(opts.OutDir, dirMode); err != nil {
		return Result{}, fmt.Errorf("mkdir %s: %w", opts.OutDir, err)
	}

	// 1. JCS manifest file (File/v1 embeds these exact bytes).
	manifestPath := filepath.Join(opts.OutDir, manifestFileName)
	if err = os.WriteFile(manifestPath, manifestJCS, fileMode); err != nil {
		return Result{}, fmt.Errorf("write manifest: %w", err)
	}

	// 2. release-content tree, driven by the manifest bundlePaths.
	contentDir := filepath.Join(opts.OutDir, contentDirName)
	if err = os.RemoveAll(contentDir); err != nil {
		return Result{}, fmt.Errorf("clean %s: %w", contentDir, err)
	}
	files, err := writeContent(manifest, content, contentDir)
	if err != nil {
		return Result{}, err
	}

	// 3. component-constructor.yaml.
	constructorPath := filepath.Join(opts.OutDir, constructorFileName)
	cy, err := constructorYAML(opts)
	if err != nil {
		return Result{}, err
	}
	if err = os.WriteFile(constructorPath, cy, fileMode); err != nil {
		return Result{}, fmt.Errorf("write constructor: %w", err)
	}

	// 4. Record this release as the predecessor for the next release, bound to
	// the exact manifest bytes (spec: previousRelease binds the chain to manifest
	// bytes), then persist the ledger for the operator to commit. Written only
	// after the bundle succeeds, so a failed build does not advance state. The
	// ledger is committed; the rest of OutDir is a build artifact.
	ledger.RecordRelease(opts.SchemaVersion, digest.Bytes(manifestJCS))
	ledgerBytes, err := ledger.Marshal()
	if err != nil {
		return Result{}, err
	}
	if opts.LedgerPath != "" {
		if err = os.MkdirAll(filepath.Dir(opts.LedgerPath), dirMode); err != nil {
			return Result{}, fmt.Errorf("mkdir %s: %w", filepath.Dir(opts.LedgerPath), err)
		}
		if err = os.WriteFile(opts.LedgerPath, append(ledgerBytes, '\n'), fileMode); err != nil {
			return Result{}, fmt.Errorf("write ledger: %w", err)
		}
	}

	return Result{
		ManifestPath:    manifestPath,
		ConstructorPath: constructorPath,
		ContentDir:      contentDir,
		LedgerPath:      opts.LedgerPath,
		Files:           files,
	}, nil
}

// bindMappingPayloads points every source-mapping payload descriptor at the bound
// descriptor bytes the content map holds. BuildManifest records the authored
// payload (the ledger change-detector keys on authored content), but the shipped
// and validated payload is the selector-bound descriptor. The digest and size are
// recomputed from the bound bytes, so the manifest payload digest equals the
// content digest and the manifest round-trips through the schema-artifacts parser.
func bindMappingPayloads(m *release.Manifest, content map[string][]byte) error {
	for i := range m.Artifacts {
		a := &m.Artifacts[i]
		if a.Kind != string(artifact.KindSourceMapping) {
			continue
		}
		bound, ok := content[a.Payload.BundlePath]
		if !ok {
			return fmt.Errorf("no bound content for source-mapping payload bundlePath %q", a.Payload.BundlePath)
		}
		a.Payload.Digest = digest.Bytes(bound)
		a.Payload.Size = int64(len(bound))
	}
	return nil
}

// writeContent writes each manifest payload and resource at its bundlePath under
// contentDir, verifying the written bytes match the manifest descriptor. It
// enforces the SDD content rules: every bundlePath resolves to exactly one
// regular file, each bundlePath is a clean relative path, and no two descriptors
// share a path.
func writeContent(m release.Manifest, content map[string][]byte, contentDir string) ([]string, error) {
	type item struct {
		bundlePath string
		digest     string
		size       int64
	}
	var items []item
	for _, a := range m.Artifacts {
		items = append(items, item{a.Payload.BundlePath, a.Payload.Digest, a.Payload.Size})
		for _, r := range a.Resources {
			items = append(items, item{r.BundlePath, r.Digest, r.Size})
		}
	}

	seen := map[string]bool{}
	var written []string
	for _, it := range items {
		if err := checkRelPath(it.bundlePath); err != nil {
			return nil, err
		}
		if seen[it.bundlePath] {
			return nil, fmt.Errorf("bundlePath %q is referenced by more than one descriptor", it.bundlePath)
		}
		seen[it.bundlePath] = true

		b, ok := content[it.bundlePath]
		if !ok {
			return nil, fmt.Errorf("manifest names bundlePath %q but no content was derived for it", it.bundlePath)
		}
		if got := digest.Bytes(b); got != it.digest {
			return nil, fmt.Errorf("bundlePath %q: content digest %s does not match manifest %s", it.bundlePath, got, it.digest)
		}
		if int64(len(b)) != it.size {
			return nil, fmt.Errorf("bundlePath %q: content size %d does not match manifest %d", it.bundlePath, len(b), it.size)
		}

		dst := filepath.Join(contentDir, filepath.FromSlash(it.bundlePath))
		if err := os.MkdirAll(filepath.Dir(dst), dirMode); err != nil {
			return nil, fmt.Errorf("mkdir %s: %w", filepath.Dir(dst), err)
		}
		if err := os.WriteFile(dst, b, fileMode); err != nil {
			return nil, fmt.Errorf("write %s: %w", dst, err)
		}
		written = append(written, it.bundlePath)
	}

	// Every derived file must be named by exactly one bundlePath. A derived file
	// with no bundlePath would ship unreferenced content.
	for bp := range content {
		if !seen[bp] {
			return nil, fmt.Errorf("derived content %q has no manifest bundlePath", bp)
		}
	}

	sort.Strings(written)
	return written, nil
}

// contentBytes re-derives the exact bytes for every artifact file, keyed by the
// bundlePath the release builder assigns (via release.BundlePath, the shared
// definition). A schema/context payload is converted YAML->JSON; a source-mapping
// descriptor is converted YAML->JSON and then bound to revByType (the release's
// schema revisions) and to each program's computed digest, so the shipped
// descriptor carries the revision selector and program digest the schema-artifacts
// parser requires; a program file is read verbatim, because the digest commits to
// its exact bytes. release.ResolveProgramFiles reads each program and derives its
// bytes and digest from one read, so the bytes shipped here and the digest bound
// into the descriptor agree. The manifest resources resolve the same files the
// same way, so the content and the manifest commit to identical bytes.
func contentBytes(root string, revByType map[string]string) (map[string][]byte, error) {
	arts, err := artifact.Discover(root)
	if err != nil {
		return nil, fmt.Errorf("discover artifacts: %w", err)
	}

	out := map[string][]byte{}
	put := func(bp string, b []byte) error {
		if _, exists := out[bp]; exists {
			return fmt.Errorf("two artifacts derive the same bundlePath %q", bp)
		}
		out[bp] = b
		return nil
	}
	addConverted := func(yamlPath string) error {
		b, err := convert.File(yamlPath)
		if err != nil {
			return err
		}
		bp, err := release.BundlePath(root, release.ReplaceExt(yamlPath, ".json"))
		if err != nil {
			return err
		}
		return put(bp, b)
	}
	// addBoundDescriptor converts the authored descriptor, then binds the release
	// revision selectors and each program's computed digest into it. programDigests
	// maps each programRef to the digest of the program bytes the bundle ships, so
	// the descriptor's programDigest equals the program resource digest by
	// construction.
	addBoundDescriptor := func(yamlPath string, programDigests map[string]string) error {
		b, err := convert.File(yamlPath)
		if err != nil {
			return err
		}
		bound, err := release.BindSelectors(b, revByType, programDigests)
		if err != nil {
			return err
		}
		bp, err := release.BundlePath(root, release.ReplaceExt(yamlPath, ".json"))
		if err != nil {
			return err
		}
		return put(bp, bound)
	}

	for _, a := range arts {
		switch a.Kind {
		case artifact.KindSchema, artifact.KindContext:
			if err := addConverted(a.PayloadFile); err != nil {
				return nil, err
			}
		case artifact.KindSourceMapping:
			// Resolve every program once: ship its bytes verbatim and bind its
			// digest into the descriptor, so both derive from the same read.
			programs, err := release.ResolveProgramFiles(a.DescriptorFile, a.Dir, root)
			if err != nil {
				return nil, err
			}
			programDigests := make(map[string]string, len(programs))
			for _, p := range programs {
				if err := put(p.BundlePath, p.Bytes); err != nil {
					return nil, err
				}
				programDigests[p.Ref] = p.Digest
			}
			if err := addBoundDescriptor(a.DescriptorFile, programDigests); err != nil {
				return nil, err
			}
		default:
			return nil, fmt.Errorf("%s: unknown kind %q", a.Dir, a.Kind)
		}
	}
	return out, nil
}

// checkRelPath rejects a bundlePath that is not a clean, relative, slash path.
// The importer rejects absolute paths, backslashes, empty segments, and `.`/`..`
// segments; the publisher prevalidates the same way before construction.
func checkRelPath(p string) error {
	if p == "" {
		return fmt.Errorf("empty bundlePath")
	}
	if strings.Contains(p, `\`) {
		return fmt.Errorf("bundlePath %q contains a backslash", p)
	}
	if filepath.IsAbs(p) || strings.HasPrefix(p, "/") {
		return fmt.Errorf("bundlePath %q is not relative", p)
	}
	for _, seg := range strings.Split(p, "/") {
		switch seg {
		case "", ".", "..":
			return fmt.Errorf("bundlePath %q has an empty, %q, or %q segment", p, ".", "..")
		}
	}
	return nil
}
