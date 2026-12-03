package convert

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBytes_Deterministic(t *testing.T) {
	src := []byte("b: 2\na: 1\nc:\n  z: 26\n  y: 25\n")
	first, err := Bytes(src)
	require.NoError(t, err)
	second, err := Bytes(src)
	require.NoError(t, err)
	assert.Equal(t, first, second, "conversion must be byte-identical")
}

func TestBytes_SortsKeys(t *testing.T) {
	src := []byte("b: 2\na: 1\n")
	out, err := Bytes(src)
	require.NoError(t, err)
	assert.Equal(t, `{"a":1,"b":2}`, string(out))
}

func TestBytes_NoTrailingNewline(t *testing.T) {
	out, err := Bytes([]byte("a: 1\n"))
	require.NoError(t, err)
	assert.NotContains(t, string(out), "\n")
}

func TestBytes_RejectsDisallowedYAML(t *testing.T) {
	// An anchor must be rejected before conversion.
	_, err := Bytes([]byte("base: &a\n  x: 1\nuse: *a\n"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "anchor")
}
