// Command data-schemas-tool converts and validates authored schema artifacts.
//
// Usage:
//
//	tool convert <file.yaml>        print deterministic JSON for one artifact
//	tool validate [artifactsDir]    validate every artifact (default ../artifacts)
//
// The same binary runs locally and in CI. validate exits non-zero on the first
// failure set, naming each failing artifact and location.
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/operational-context-graph/data-schemas/tools/internal/bundle"
	"github.com/operational-context-graph/data-schemas/tools/internal/generate"
	"github.com/operational-context-graph/data-schemas/tools/internal/release"
	"github.com/operational-context-graph/data-schemas/tools/pkg/convert"
	"github.com/operational-context-graph/data-schemas/tools/pkg/validate"
)

// defaultRegistryOrigin is the placeholder host for canonicalUri. The real
// publication host is a team handshake item; override with --registry-origin.
const defaultRegistryOrigin = "https://operational-context-graph.dev"

// defaultManifestSchemaID is the $schema of the manifest format document.
const defaultManifestSchemaID = defaultRegistryOrigin + "/meta/schema-release-manifest"

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	switch os.Args[1] {
	case "convert":
		os.Exit(runConvert(os.Args[2:]))
	case "validate":
		os.Exit(runValidate(os.Args[2:]))
	case "generate":
		os.Exit(runGenerate(os.Args[2:]))
	case "release":
		os.Exit(runRelease(os.Args[2:]))
	case "bundle":
		os.Exit(runBundle(os.Args[2:]))
	default:
		fmt.Fprintf(os.Stderr, "unknown subcommand %q\n", os.Args[1])
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `usage:
  tool convert <file.yaml>
  tool validate [--schemas <dir>] [artifactsDir]   (flags before the dir; default ../artifacts)
  tool generate [--out <dir>] [artifactsDir]       (flags before the dir; default ../artifacts -> ../gen)
  tool release --schema-version <semver> [--out <dir>] [--repository <uri>] [--commit <sha>] [artifactsDir]
  tool bundle --schema-version <semver> [--out <dir>] [--repository <uri>] [--commit <sha>] [--registry-origin <uri>] [--component <name>] [--provider <name>] [--ledger <path>] [artifactsDir]
`)
}

func runConvert(args []string) int {
	if len(args) != 1 {
		fmt.Fprintln(os.Stderr, "convert: want exactly one file path")
		return 2
	}
	b, err := convert.File(args[0])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	fmt.Println(string(b))
	return 0
}

func runValidate(args []string) int {
	fs := flag.NewFlagSet("validate", flag.ContinueOnError)
	schemasFlag := fs.String("schemas", "", "directory of meta-schemas (default: a schemas/ sibling of the artifacts dir)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	root, err := positionalDir(fs.Args(), "validate")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}

	schemasDir := *schemasFlag
	if schemasDir == "" {
		schemasDir = defaultSchemasDir(root)
	}
	if info, err := os.Stat(schemasDir); err != nil || !info.IsDir() {
		fmt.Fprintf(os.Stderr, "schemas directory not found: %s\n", schemasDir)
		fmt.Fprintln(os.Stderr, "pass --schemas <dir> to set it explicitly")
		return 2
	}

	errs := validate.Tree(root, schemasDir)
	if len(errs) > 0 {
		for _, e := range errs {
			fmt.Fprintln(os.Stderr, "FAIL:", e)
		}
		fmt.Fprintf(os.Stderr, "\n%d validation error(s)\n", len(errs))
		return 1
	}
	fmt.Println("OK: all artifacts valid")
	return 0
}

func runGenerate(args []string) int {
	fs := flag.NewFlagSet("generate", flag.ContinueOnError)
	outFlag := fs.String("out", "", "output directory for generated JSON (default: a gen/ sibling of the artifacts dir)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	root, err := positionalDir(fs.Args(), "generate")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	outDir := *outFlag
	if outDir == "" {
		outDir = filepath.Join(filepath.Dir(filepath.Clean(root)), "gen")
	}

	written, err := generate.Tree(root, outDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	fmt.Printf("generated %d file(s) into %s\n", len(written), outDir)
	return 0
}

func runRelease(args []string) int {
	fs := flag.NewFlagSet("release", flag.ContinueOnError)
	schemaVersion := fs.String("schema-version", "", "semantic version of this release (required)")
	outFlag := fs.String("out", "", "output directory for the release input (default: a release/ sibling of the artifacts dir)")
	repoFlag := fs.String("repository", "", "release source repository URI (default: git remote origin)")
	commitFlag := fs.String("commit", "", "release source commit (default: git HEAD)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	root, err := positionalDir(fs.Args(), "release")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	if *schemaVersion == "" {
		fmt.Fprintln(os.Stderr, "release: --schema-version is required")
		return 2
	}

	src := release.Source{Repository: *repoFlag, Commit: *commitFlag}
	if err = resolveSource(&src, root); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}

	input, err := release.Build(root, *schemaVersion, src)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	b, err := input.Marshal()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}

	outDir := *outFlag
	if outDir == "" {
		outDir = filepath.Join(filepath.Dir(filepath.Clean(root)), "release")
	}
	if err := os.MkdirAll(outDir, 0o750); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	outPath := filepath.Join(outDir, "release-input.json")
	if err := os.WriteFile(outPath, append(b, '\n'), 0o600); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	fmt.Printf("wrote %s (%d artifacts)\n", outPath, len(input.Artifacts))
	return 0
}

func runBundle(args []string) int {
	fs := flag.NewFlagSet("bundle", flag.ContinueOnError)
	schemaVersion := fs.String("schema-version", "", "semantic version of this release (required)")
	outFlag := fs.String("out", "", "output directory for the bundle (default: a release/ sibling of the artifacts dir)")
	repoFlag := fs.String("repository", "", "release source repository URI (default: git remote origin)")
	commitFlag := fs.String("commit", "", "release source commit (default: git HEAD)")
	originFlag := fs.String("registry-origin", defaultRegistryOrigin, "base for canonicalUri (placeholder host OK)")
	componentFlag := fs.String("component", bundle.DefaultComponent, "OCM component name / GHCR target")
	providerFlag := fs.String("provider", bundle.DefaultProvider, "OCM component provider name")
	ledgerFlag := fs.String("ledger", "", "committed revision ledger path (default: releases/revisions.json beside the artifacts dir)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	root, err := positionalDir(fs.Args(), "bundle")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	if *schemaVersion == "" {
		fmt.Fprintln(os.Stderr, "bundle: --schema-version is required")
		return 2
	}

	src := release.Source{Repository: *repoFlag, Commit: *commitFlag}
	if err = resolveSource(&src, root); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}

	outDir := *outFlag
	if outDir == "" {
		outDir = filepath.Join(filepath.Dir(filepath.Clean(root)), "release")
	}
	ledgerPath := *ledgerFlag
	if ledgerPath == "" {
		ledgerPath = filepath.Join(filepath.Dir(filepath.Clean(root)), "releases", "revisions.json")
	}

	res, err := bundle.Build(bundle.Options{
		Root:           root,
		OutDir:         outDir,
		LedgerPath:     ledgerPath,
		SchemaVersion:  *schemaVersion,
		Source:         src,
		RegistryOrigin: *originFlag,
		Component:      *componentFlag,
		Provider:       *providerFlag,
		FormatSchemaID: defaultManifestSchemaID,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	fmt.Printf("wrote %s\n", res.ManifestPath)
	fmt.Printf("wrote %s (%d files)\n", res.ContentDir, len(res.Files))
	fmt.Printf("wrote %s\n", res.ConstructorPath)
	if res.LedgerPath != "" {
		fmt.Printf("wrote %s (commit this)\n", res.LedgerPath)
	}
	return 0
}

// resolveSource fills an empty repository or commit from git in dir, and errors
// if either stays empty.
func resolveSource(src *release.Source, dir string) error {
	if src.Repository == "" {
		src.Repository = gitOutput(dir, "config", "--get", "remote.origin.url")
	}
	if src.Commit == "" {
		src.Commit = gitOutput(dir, "rev-parse", "HEAD")
	}
	if src.Repository == "" || src.Commit == "" {
		return fmt.Errorf("could not resolve git source; pass --repository and --commit")
	}
	return nil
}

// gitOutput runs a git command in dir and returns trimmed stdout, or "" on error.
func gitOutput(dir string, args ...string) string {
	cmd := exec.Command("git", args...) //nolint:gosec // fixed binary, hardcoded literal args; dir is the artifacts path, no user-controlled command
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// defaultSchemasDir locates the schemas/ directory as a sibling of the
// artifacts directory.
func defaultSchemasDir(artifactsDir string) string {
	return filepath.Join(filepath.Dir(filepath.Clean(artifactsDir)), "schemas")
}

// positionalDir returns the single optional positional artifacts directory from
// the leftover args after flag parsing, defaulting to ../artifacts. Flags must
// precede the positional; Go's flag package stops parsing at the first non-flag
// token, so a flag placed after the positional lands here. Rejecting such a
// token turns that silent mistake into a clear error.
func positionalDir(rest []string, cmd string) (string, error) {
	root := "../artifacts"
	for _, a := range rest {
		if strings.HasPrefix(a, "-") {
			return "", fmt.Errorf("%s: flags must come before the artifacts directory; move %q earlier", cmd, a)
		}
	}
	if len(rest) > 1 {
		return "", fmt.Errorf("%s: expected at most one artifacts directory, got %d", cmd, len(rest))
	}
	if len(rest) == 1 {
		root = rest[0]
	}
	return root, nil
}
