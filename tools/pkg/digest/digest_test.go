package digest

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestBytes_KnownVector(t *testing.T) {
	// SHA-256 of the empty input.
	assert.Equal(t,
		"sha-256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
		Bytes(nil))
}

func TestBytes_Prefix(t *testing.T) {
	assert.Contains(t, Bytes([]byte("x")), Prefix)
}
