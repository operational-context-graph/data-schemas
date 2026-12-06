package validate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// repoRoot returns the repository root, two levels up from this package.
func repoRoot(t *testing.T) string {
	t.Helper()
	abs, err := filepath.Abs(filepath.Join("..", "..", ".."))
	require.NoError(t, err)
	return abs
}

func TestTree_RealArtifactsValid(t *testing.T) {
	root := repoRoot(t)
	errs := Tree(filepath.Join(root, "artifacts"), filepath.Join(root, "schemas"))
	assert.Empty(t, errs, "the committed artifacts must all validate: %v", errs)
}

func TestTree_FailsOnTamperedDigest(t *testing.T) {
	root := repoRoot(t)

	// Copy artifacts and schemas into a temp tree so the test can tamper safely.
	tmp := t.TempDir()
	copyTree(t, filepath.Join(root, "artifacts"), filepath.Join(tmp, "artifacts"))
	copyTree(t, filepath.Join(root, "schemas"), filepath.Join(tmp, "schemas"))

	// Flip a byte in one transformation program so its digest no longer matches.
	prog := filepath.Join(tmp, "artifacts", "source-mapping", "netbox-device", "device", "transformation.json")
	b, err := os.ReadFile(prog) //nolint:gosec // test reads a path it just constructed under a temp dir
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(prog, append(b, ' '), 0o600))

	errs := Tree(filepath.Join(tmp, "artifacts"), filepath.Join(tmp, "schemas"))
	require.NotEmpty(t, errs, "a tampered program must fail validation")
	assert.Contains(t, joinErrs(errs), "programDigest mismatch")
}

func TestTree_RejectsTraversalProgramRef(t *testing.T) {
	root := repoRoot(t)

	tmp := t.TempDir()
	copyTree(t, filepath.Join(root, "artifacts"), filepath.Join(tmp, "artifacts"))
	copyTree(t, filepath.Join(root, "schemas"), filepath.Join(tmp, "schemas"))

	// Point a descriptor's programRef outside the mapping directory.
	desc := filepath.Join(tmp, "artifacts", "source-mapping", "netbox-device", "device", "descriptor.yaml")
	b, err := os.ReadFile(desc) //nolint:gosec // test reads a path it just constructed under a temp dir
	require.NoError(t, err)
	tampered := strings.Replace(string(b), "programRef: transformation.json", "programRef: ../../../../../../etc/passwd", 1)
	require.NotEqual(t, string(b), tampered, "the programRef line must have been replaced")
	require.NoError(t, os.WriteFile(desc, []byte(tampered), 0o600))

	errs := Tree(filepath.Join(tmp, "artifacts"), filepath.Join(tmp, "schemas"))
	require.NotEmpty(t, errs, "a traversal programRef must fail validation")
	assert.Contains(t, joinErrs(errs), "escapes the mapping directory")
}

func TestTree_RejectsDanglingContextDescribes(t *testing.T) {
	root := repoRoot(t)

	tmp := t.TempDir()
	copyTree(t, filepath.Join(root, "artifacts"), filepath.Join(tmp, "artifacts"))
	copyTree(t, filepath.Join(root, "schemas"), filepath.Join(tmp, "schemas"))

	// Point the context at a well-formed but non-existent schema $id.
	ctx := filepath.Join(tmp, "artifacts", "context", "load-balancer", "context.yaml")
	b, err := os.ReadFile(ctx) //nolint:gosec // test reads a path it just constructed under a temp dir
	require.NoError(t, err)
	tampered := strings.Replace(string(b),
		"https://operational-context-graph.dev/schema/load-balancer",
		"https://operational-context-graph.dev/schema/ghost", 1)
	require.NotEqual(t, string(b), tampered, "the x-describes line must have been replaced")
	require.NoError(t, os.WriteFile(ctx, []byte(tampered), 0o600))

	errs := Tree(filepath.Join(tmp, "artifacts"), filepath.Join(tmp, "schemas"))
	require.NotEmpty(t, errs, "a dangling x-describes must fail validation")
	assert.Contains(t, joinErrs(errs), "does not resolve to a known schema")
}

func TestTree_RejectsSymlinkProgramRef(t *testing.T) {
	root := repoRoot(t)

	tmp := t.TempDir()
	copyTree(t, filepath.Join(root, "artifacts"), filepath.Join(tmp, "artifacts"))
	copyTree(t, filepath.Join(root, "schemas"), filepath.Join(tmp, "schemas"))

	// Replace a program file with a symlink pointing outside the mapping dir.
	// The programRef stays lexically inside the directory, so only symlink
	// resolution catches it.
	mapDir := filepath.Join(tmp, "artifacts", "source-mapping", "netbox-device", "device")
	prog := filepath.Join(mapDir, "transformation.json")
	outside := filepath.Join(tmp, "secret.txt")
	require.NoError(t, os.WriteFile(outside, []byte("{}"), 0o600))
	require.NoError(t, os.Remove(prog))
	require.NoError(t, os.Symlink(outside, prog))

	errs := Tree(filepath.Join(tmp, "artifacts"), filepath.Join(tmp, "schemas"))
	require.NotEmpty(t, errs, "a symlink escaping the mapping dir must fail validation")
	assert.Contains(t, joinErrs(errs), "symlink")
}

// tamperDescriptor copies the tree, applies a string replacement to one mapping's
// descriptor.yaml, and returns the validation errors.
func tamperDescriptor(t *testing.T, mapping, old, new string) []error {
	t.Helper()
	root := repoRoot(t)
	tmp := t.TempDir()
	copyTree(t, filepath.Join(root, "artifacts"), filepath.Join(tmp, "artifacts"))
	copyTree(t, filepath.Join(root, "schemas"), filepath.Join(tmp, "schemas"))

	desc := filepath.Join(tmp, "artifacts", "source-mapping", "netbox-device", mapping, "descriptor.yaml")
	b, err := os.ReadFile(desc) //nolint:gosec // test reads a path it just constructed under a temp dir
	require.NoError(t, err)
	tampered := strings.Replace(string(b), old, new, 1)
	require.NotEqual(t, string(b), tampered, "the replacement %q must have matched", old)
	require.NoError(t, os.WriteFile(desc, []byte(tampered), 0o600))

	return Tree(filepath.Join(tmp, "artifacts"), filepath.Join(tmp, "schemas"))
}

func TestTree_RejectsMissingCardinality(t *testing.T) {
	errs := tamperDescriptor(t, "device", "      cardinality: one\n", "")
	require.NotEmpty(t, errs, "a transformation missing cardinality must fail")
	assert.Contains(t, joinErrs(errs), "descriptor")
}

func TestTree_RejectsMissingFormatVersion(t *testing.T) {
	errs := tamperDescriptor(t, "device", "formatVersion: \"0.1.0\"\n", "")
	require.NotEmpty(t, errs, "a descriptor missing formatVersion must fail")
	assert.Contains(t, joinErrs(errs), "descriptor")
}

func TestTree_RejectsSourceRecordTarget(t *testing.T) {
	// Point a transformation at the netbox-device source-record schema.
	errs := tamperDescriptor(t, "device", "        id: device\n      cardinality: one", "        id: netbox-device\n      cardinality: one")
	require.NotEmpty(t, errs, "targeting a source-record schema must fail")
	assert.Contains(t, joinErrs(errs), "source-record")
}

func copyTree(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o750)
		}
		b, err := os.ReadFile(path) //nolint:gosec // test copies files from a path provided by WalkDir
		if err != nil {
			return err
		}
		return os.WriteFile(target, b, 0o600)
	})
	require.NoError(t, err)
}

func joinErrs(errs []error) string {
	s := ""
	for _, e := range errs {
		s += e.Error() + "\n"
	}
	return s
}
