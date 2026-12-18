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
	errs := Tree(filepath.Join(root, "artifacts"))
	assert.Empty(t, errs, "the committed artifacts must all validate: %v", errs)
}

func TestTree_RejectsDanglingContextDescribes(t *testing.T) {
	root := repoRoot(t)

	tmp := t.TempDir()
	copyTree(t, filepath.Join(root, "artifacts"), filepath.Join(tmp, "artifacts"))

	// Point the context at a well-formed but non-existent schema $id.
	ctx := filepath.Join(tmp, "artifacts", "context", "load-balancer", "context.yaml")
	b, err := os.ReadFile(ctx) //nolint:gosec // test reads a path it just constructed under a temp dir
	require.NoError(t, err)
	tampered := strings.Replace(string(b),
		"https://operational-context-graph.dev/schema/load-balancer",
		"https://operational-context-graph.dev/schema/ghost", 1)
	require.NotEqual(t, string(b), tampered, "the x-describes line must have been replaced")
	require.NoError(t, os.WriteFile(ctx, []byte(tampered), 0o600))

	errs := Tree(filepath.Join(tmp, "artifacts"))
	require.NotEmpty(t, errs, "a dangling x-describes must fail validation")
	assert.Contains(t, joinErrs(errs), "does not resolve to a known schema")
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
