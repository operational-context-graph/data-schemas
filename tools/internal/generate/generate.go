// Package generate writes the deterministic JSON derivation of authored
// artifacts to an output directory.
//
// The JSON is a pure function of the authored YAML, so generation runs at every
// stage (local, CI, release) and always produces the same bytes. Only the
// release run persists these bytes into the manifest and bundle. The output
// directory is gitignored; the authored YAML is the single source of truth.
package generate

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/operational-context-graph/data-schemas/tools/pkg/artifact"
	"github.com/operational-context-graph/data-schemas/tools/pkg/convert"

	"github.com/operational-context-graph/data-schemas/tools/internal/release"
)

// Tree generates JSON for every artifact under root into outDir, mirroring the
// artifact directory layout. It returns the list of files written.
//
// A schema or context payload YAML is converted to JSON. A source mapping's
// descriptor YAML is converted and each program reference gets its programDigest
// injected (see release.DescriptorJSON); its program files are copied verbatim.
// The descriptor's programDigest binds the exact program bytes, so the generated
// descriptor commits to the programs it ships.
func Tree(root, outDir string) ([]string, error) {
	arts, err := artifact.Discover(root)
	if err != nil {
		return nil, fmt.Errorf("discover artifacts: %w", err)
	}

	var written []string
	for _, a := range arts {
		switch a.Kind {
		case artifact.KindSchema, artifact.KindContext:
			out, err := convertTo(a.PayloadFile, root, outDir)
			if err != nil {
				return nil, err
			}
			written = append(written, out)
		case artifact.KindSourceMapping:
			outs, err := generateMapping(a.Dir, root, outDir)
			if err != nil {
				return nil, err
			}
			written = append(written, outs...)
		default:
			return nil, fmt.Errorf("%s: unknown kind %q", a.Dir, a.Kind)
		}
	}
	return written, nil
}

// convertTo converts a YAML payload to JSON and writes it under outDir at the
// same relative path, with a .json extension.
func convertTo(payloadPath, root, outDir string) (string, error) {
	jsonBytes, err := convert.File(payloadPath)
	if err != nil {
		return "", err
	}
	outPath, err := outPathFor(payloadPath, root, outDir, ".json")
	if err != nil {
		return "", err
	}
	if err := writeFile(outPath, jsonBytes); err != nil {
		return "", err
	}
	return outPath, nil
}

// generateMapping converts a source mapping descriptor (injecting each
// program's programDigest) and copies its referenced program files verbatim.
// Program files are copied by descriptor programRef, not by directory walk, so
// the generated tree ships exactly the files the descriptor and bundle name; a
// stray unreferenced file in the mapping directory is not emitted.
func generateMapping(dir, root, outDir string) ([]string, error) {
	var written []string

	descriptorPath := filepath.Join(dir, "descriptor.yaml")
	descJSON, err := release.DescriptorJSON(descriptorPath, dir)
	if err != nil {
		return nil, err
	}
	descOut, err := outPathFor(descriptorPath, root, outDir, ".json")
	if err != nil {
		return nil, err
	}
	if err = writeFile(descOut, descJSON); err != nil {
		return nil, err
	}
	written = append(written, descOut)

	refs, err := release.ProgramRefs(descriptorPath)
	if err != nil {
		return nil, err
	}
	for _, ref := range refs {
		if err := release.CheckProgramRef(ref); err != nil {
			return nil, err
		}
		src := filepath.Join(dir, ref)
		b, err := os.ReadFile(src) //nolint:gosec // ref is validated by release.CheckProgramRef to be a clean relative path inside the mapping dir
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", src, err)
		}
		outPath, err := outPathFor(src, root, outDir, "")
		if err != nil {
			return nil, err
		}
		if err := writeFile(outPath, b); err != nil {
			return nil, err
		}
		written = append(written, outPath)
	}
	return written, nil
}

// outPathFor maps an artifact-relative source path into outDir. When newExt is
// non-empty it replaces the source extension (used to turn .yaml into .json).
// The mapped path is confirmed to stay inside outDir so a source path outside
// the artifact tree cannot cause a write outside the output directory.
func outPathFor(srcPath, root, outDir, newExt string) (string, error) {
	rel, err := filepath.Rel(root, srcPath)
	if err != nil {
		return "", fmt.Errorf("relativize %s: %w", srcPath, err)
	}
	if newExt != "" {
		rel = rel[:len(rel)-len(filepath.Ext(rel))] + newExt
	}
	outPath := filepath.Join(outDir, rel)

	// Containment: the mapped path must stay under outDir. A srcPath that does
	// not sit beneath root yields a rel with leading "..", which would escape.
	within, err := filepath.Rel(outDir, outPath)
	if err != nil {
		return "", fmt.Errorf("output path %q is not within %q: %w", outPath, outDir, err)
	}
	if within == ".." || strings.HasPrefix(within, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("output path %q escapes the output directory %q", outPath, outDir)
	}
	return outPath, nil
}

func writeFile(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return fmt.Errorf("mkdir %s: %w", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, b, 0o600); err != nil { //nolint:gosec // path is confirmed within outDir by outPathFor's containment check
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}
