package yamlfeatures

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func read(t *testing.T, rel string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", rel)) //nolint:gosec // test reads a fixed fixture path under testdata/
	require.NoError(t, err)
	return b
}

func TestCheck_RejectsDisallowed(t *testing.T) {
	cases := []struct {
		file    string
		feature string
	}{
		{"bad-yaml/anchor-alias.yaml", "anchor"},
		{"bad-yaml/merge-key.yaml", "merge key"},
		{"bad-yaml/explicit-tag.yaml", "tag"},
		{"bad-yaml/non-string-key.yaml", "non-string key"},
		{"bad-yaml/non-finite.yaml", "non-finite number"},
		{"bad-yaml/implicit-octal.yaml", "implicit type coercion"},
	}
	for _, tc := range cases {
		t.Run(tc.file, func(t *testing.T) {
			err := Check(read(t, tc.file))
			require.Error(t, err, "expected %s to be rejected", tc.file)
			assert.Contains(t, err.Error(), tc.feature)
		})
	}
}

func TestCheck_PositionedMessage(t *testing.T) {
	// The anchor fixture declares the anchor on line 1.
	err := Check(read(t, "bad-yaml/anchor-alias.yaml"))
	require.Error(t, err)
	var v Violation
	require.ErrorAs(t, err, &v)
	assert.Equal(t, "anchor", v.Feature)
	assert.Positive(t, v.Line)
}

func TestCheck_AcceptsClean(t *testing.T) {
	assert.NoError(t, Check(read(t, "good-yaml/clean.yaml")))
}

func TestCheck_AcceptsExtremeExponent(t *testing.T) {
	// 1e-400 underflows to 0 and 1e400 is kept as a string: both are standard
	// IEEE 754 / JSON behavior and convert without error, so Check accepts them.
	assert.NoError(t, Check([]byte("tiny: 1e-400\n")))
	assert.NoError(t, Check([]byte("huge: 1e400\n")))
}

func TestCheck_AcceptsEmpty(t *testing.T) {
	assert.NoError(t, Check([]byte("")))
}
