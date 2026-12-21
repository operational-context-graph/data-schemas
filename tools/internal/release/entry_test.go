package release

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/operational-context-graph/data-schemas/tools/pkg/digest"
)

// writeMapping writes a minimal source-mapping fixture (descriptor plus a
// condition and a transformation program) under dir and returns the descriptor
// path. The authored descriptor carries programRef only, no programDigest.
func writeMapping(t *testing.T, dir, condition, transformation string) string {
	t.Helper()
	require.NoError(t, os.MkdirAll(dir, 0o750))
	descriptor := "" +
		"$schema: \"https://operational-context-graph.dev/meta/source-mapping-descriptor\"\n" +
		"formatVersion: \"0.1.0\"\n" +
		"id: example\n" +
		"sourceSchema:\n" +
		"  id: netbox-device\n" +
		"engine:\n" +
		"  language: ocg-sml\n" +
		"  languageVersion: \"0.1.0\"\n" +
		"  executionProfile: ocg-custom-transformations\n" +
		"programs:\n" +
		"  condition:\n" +
		"    programRef: condition.cel\n" +
		"  transformations:\n" +
		"    - targetSchema:\n" +
		"        id: edge\n" +
		"      cardinality: one\n" +
		"      programRef: transformation.json\n"
	descriptorPath := filepath.Join(dir, "descriptor.yaml")
	require.NoError(t, os.WriteFile(descriptorPath, []byte(descriptor), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "condition.cel"), []byte(condition), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "transformation.json"), []byte(transformation), 0o600))
	return descriptorPath
}

// TestResolveMapping_InjectsProgramDigest confirms the generated descriptor
// carries a programDigest equal to the sha-256: of the referenced program bytes.
func TestResolveMapping_InjectsProgramDigest(t *testing.T) {
	dir := t.TempDir()
	cond := "source.x == 1\n"
	trans := "{\"version\":\"0.1.0\"}\n"
	descriptorPath := writeMapping(t, dir, cond, trans)

	_, out, err := ResolveMapping(descriptorPath, dir, dir)
	require.NoError(t, err)

	s := string(out)
	assert.Contains(t, s, "\"programDigest\":\""+digest.Bytes([]byte(cond)))
	assert.Contains(t, s, "\"programDigest\":\""+digest.Bytes([]byte(trans)))
}

// TestResolveMapping_ChangesWithProgramBytes is the regression test for the
// stale-revision bug: a program-file change with an UNCHANGED descriptor must
// change the descriptor payload digest, so the revision ledger mints a new
// revision instead of reusing the stale one.
func TestResolveMapping_ChangesWithProgramBytes(t *testing.T) {
	dir := t.TempDir()
	descriptorPath := writeMapping(t, dir, "source.role == 'lb'\n", "{\"v\":1}\n")

	_, before, err := ResolveMapping(descriptorPath, dir, dir)
	require.NoError(t, err)

	// Edit the program file only; leave descriptor.yaml untouched.
	require.NoError(t, os.WriteFile(filepath.Join(dir, "condition.cel"), []byte("source.role == 'fw'\n"), 0o600))

	_, after, err := ResolveMapping(descriptorPath, dir, dir)
	require.NoError(t, err)

	assert.NotEqual(t, digest.Bytes(before), digest.Bytes(after),
		"a program-byte change must change the descriptor payload digest")
}

// TestBuildMappingEntry_PayloadTracksPrograms confirms the fix at the
// buildMappingEntry layer: the payload digest the ledger keys on reflects a
// program-byte change.
func TestBuildMappingEntry_PayloadTracksPrograms(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "source-mapping", "netbox-device", "example")
	descriptorPath := writeMapping(t, dir, "source.x == 1\n", "{\"v\":1}\n")

	in1, err := Build(root, "0.1.0", testSource())
	require.NoError(t, err)
	require.Len(t, in1.Artifacts, 1)
	before := in1.Artifacts[0].Payload.Digest

	require.NoError(t, os.WriteFile(filepath.Join(dir, "condition.cel"), []byte("source.x == 2\n"), 0o600))
	_ = descriptorPath

	in2, err := Build(root, "0.1.0", testSource())
	require.NoError(t, err)
	require.Len(t, in2.Artifacts, 1)
	after := in2.Artifacts[0].Payload.Digest

	assert.NotEqual(t, before, after,
		"the mapping payload digest must change when a program file changes")
}
