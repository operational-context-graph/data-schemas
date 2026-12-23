package generate

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestGenerateMapping_IgnoresUnreferencedProgramFiles confirms the generated
// tree ships only the descriptor and the program files it references, not a
// stray program-like file in the mapping directory. The copy is driven by the
// descriptor's programRefs, the same source the bundle uses, so the two agree.
func TestGenerateMapping_IgnoresUnreferencedProgramFiles(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "source-mapping", "netbox-device", "example")
	require.NoError(t, os.MkdirAll(dir, 0o750))
	descriptor := "" +
		"$schema: \"https://operational-context-graph.dev/meta/source-mapping-descriptor\"\n" +
		"formatVersion: \"0.1.0\"\n" +
		"id: example\n" +
		"sourceSchema:\n  id: netbox-device\n" +
		"engine:\n  language: ocg-sml\n  languageVersion: \"0.1.0\"\n  executionProfile: ocg-custom-transformations\n" +
		"programs:\n" +
		"  condition:\n    programRef: condition.cel\n" +
		"  transformations:\n    - targetSchema:\n        id: edge\n      cardinality: one\n      programRef: transformation.json\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "descriptor.yaml"), []byte(descriptor), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "condition.cel"), []byte("source.x == 1\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "transformation.json"), []byte("{\"v\":1}\n"), 0o600))
	// An unreferenced program-like file in the same directory.
	require.NoError(t, os.WriteFile(filepath.Join(dir, "scratch.json"), []byte("{\"stray\":true}\n"), 0o600))

	out := t.TempDir()
	written, err := Tree(root, out)
	require.NoError(t, err)

	outDir := filepath.Join(out, "source-mapping", "netbox-device", "example")
	assert.FileExists(t, filepath.Join(outDir, "descriptor.json"))
	assert.FileExists(t, filepath.Join(outDir, "condition.cel"))
	assert.FileExists(t, filepath.Join(outDir, "transformation.json"))
	assert.NoFileExists(t, filepath.Join(outDir, "scratch.json"))
	assert.Len(t, written, 3)
}

func repoRoot(t *testing.T) string {
	t.Helper()
	abs, err := filepath.Abs(filepath.Join("..", "..", ".."))
	require.NoError(t, err)
	return abs
}

func TestOutPathFor_StaysWithinOutDir(t *testing.T) {
	root := "/repo/artifacts"
	outDir := "/tmp/gen"

	// A source under root maps to the mirrored path inside outDir.
	got, err := outPathFor(filepath.Join(root, "schema", "device", "schema.yaml"), root, outDir, ".json")
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(outDir, "schema", "device", "schema.json"), got)

	// A source outside root yields a rel with leading "..", which must be
	// rejected rather than escaping outDir.
	_, err = outPathFor("/etc/passwd", root, outDir, ".json")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "escapes the output directory")
}

func TestTree_WritesDeterministicJSON(t *testing.T) {
	root := repoRoot(t)
	artifacts := filepath.Join(root, "artifacts")

	out1 := t.TempDir()
	written, err := Tree(artifacts, out1)
	require.NoError(t, err)
	require.NotEmpty(t, written, "generation must produce files")

	// Every written path exists and is non-empty.
	for _, p := range written {
		info, err := os.Stat(p)
		require.NoError(t, err)
		assert.Positive(t, info.Size(), "%s should be non-empty", p)
	}

	// Regenerating into a fresh dir yields byte-identical output.
	out2 := t.TempDir()
	if _, err := Tree(artifacts, out2); err != nil {
		require.NoError(t, err)
	}
	for _, p := range written {
		rel, err := filepath.Rel(out1, p)
		require.NoError(t, err)
		a, err := os.ReadFile(p) //nolint:gosec // test reads a path it just generated under a temp dir
		require.NoError(t, err)
		b, err := os.ReadFile(filepath.Join(out2, rel)) //nolint:gosec // test reads a path it just generated under a temp dir
		require.NoError(t, err)
		assert.Equal(t, a, b, "generation must be deterministic for %s", rel)
	}
}
