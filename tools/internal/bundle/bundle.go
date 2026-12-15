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

	manifestpkg "github.com/operational-context-graph/operational-context-graph/services/schema-registry/pkg/schema-artifacts/manifest"

	yaml "go.yaml.in/yaml/v3"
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

	fileMode = 0o644
	dirMode  = 0o755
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

	// Release-time descriptor validation via the schema-artifacts parser. The
	// manifest has now bound an exact revision to every artifact, so each schema
	// reference can carry the revision selector the parser requires.
	if err = release.ValidateDescriptors(manifest, opts.Root); err != nil {
		return Result{}, fmt.Errorf("descriptor validation: %w", err)
	}

	manifestJCS, err := manifest.JCS()
	if err != nil {
		return Result{}, err
	}

	// Re-derive the exact bytes for every bundlePath. The map is the content the
	// manifest descriptors commit to; the manifest is the authority on which
	// paths must exist and their digest/size.
	content, err := contentBytes(opts.Root)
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
// definition). A schema/context payload and a descriptor are converted
// YAML->JSON; a program file is read verbatim, because the digest commits to its
// exact bytes. Program files come from the descriptor's programRefs
// (release.ProgramRefs), the same source the manifest resources use, so the
// content and the manifest never diverge.
func contentBytes(root string) (map[string][]byte, error) {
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
	addVerbatim := func(path string) error {
		b, err := os.ReadFile(path) //nolint:gosec // path is a program file inside a discovered mapping directory
		if err != nil {
			return fmt.Errorf("read %s: %w", path, err)
		}
		bp, err := release.BundlePath(root, path)
		if err != nil {
			return err
		}
		return put(bp, b)
	}

	for _, a := range arts {
		switch a.Kind {
		case artifact.KindSchema, artifact.KindContext:
			if err := addConverted(a.PayloadFile); err != nil {
				return nil, err
			}
		case artifact.KindSourceMapping:
			if err := addConverted(a.DescriptorFile); err != nil {
				return nil, err
			}
			refs, err := release.ProgramRefs(a.DescriptorFile)
			if err != nil {
				return nil, err
			}
			for _, ref := range refs {
				if err := release.CheckProgramRef(ref); err != nil {
					return nil, err
				}
				if err := addVerbatim(filepath.Join(a.Dir, ref)); err != nil {
					return nil, err
				}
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

// constructorDoc is the OCM component constructor. It carries exactly the two
// resources the Schema Release Importer profile requires: the manifest via
// File/v1 and the release content via Dir/v1. The version is the literal
// ${VERSION}, resolved by ocm at `add component-version` time.
type constructorDoc struct {
	Components []constructorComponent `yaml:"components"`
}

type constructorComponent struct {
	Name      string                `yaml:"name"`
	Version   string                `yaml:"version"`
	Provider  constructorProvider   `yaml:"provider"`
	Resources []constructorResource `yaml:"resources"`
}

type constructorProvider struct {
	Name string `yaml:"name"`
}

type constructorResource struct {
	Name  string           `yaml:"name"`
	Type  string           `yaml:"type"`
	Input constructorInput `yaml:"input"`
}

// constructorInput is a File/v1 or Dir/v1 input. The Dir/v1 fields are pointers
// so File/v1 omits them.
type constructorInput struct {
	Type         string `yaml:"type"`
	Path         string `yaml:"path"`
	MediaType    string `yaml:"mediaType"`
	Compress     *bool  `yaml:"compress,omitempty"`
	Reproducible *bool  `yaml:"reproducible,omitempty"`
	PreserveDir  *bool  `yaml:"preserveDir,omitempty"`
}

// constructorYAML renders the component-constructor.yaml. The content input uses
// compress:false, reproducible:true, preserveDir:false, exactly as the SDD
// publication constructor and OCM profile require.
func constructorYAML(opts Options) ([]byte, error) {
	no, yes := false, true
	doc := constructorDoc{
		Components: []constructorComponent{{
			Name:     opts.Component,
			Version:  "${VERSION}",
			Provider: constructorProvider{Name: opts.Provider},
			Resources: []constructorResource{
				{
					Name: "schema-release-manifest",
					Type: "blob",
					Input: constructorInput{
						Type:      "File/v1",
						Path:      "./" + manifestFileName,
						MediaType: manifestpkg.MediaType,
					},
				},
				{
					Name: "schema-release-content",
					Type: "directoryTree",
					Input: constructorInput{
						Type:         "Dir/v1",
						Path:         "./" + contentDirName,
						MediaType:    "application/x-tar",
						Compress:     &no,
						Reproducible: &yes,
						PreserveDir:  &no,
					},
				},
			},
		}},
	}
	b, err := yaml.Marshal(doc)
	if err != nil {
		return nil, fmt.Errorf("marshal constructor: %w", err)
	}
	return b, nil
}
