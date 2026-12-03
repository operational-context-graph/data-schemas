// Package digest computes content digests over exact file bytes.
package digest

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
)

// Prefix is the algorithm label written before a hex digest, matching the
// descriptor format `sha-256:<hex>`.
const Prefix = "sha-256:"

// Bytes returns the SHA-256 of b as a `sha-256:<hex>` string.
func Bytes(b []byte) string {
	sum := sha256.Sum256(b)
	return Prefix + hex.EncodeToString(sum[:])
}

// File returns the SHA-256 of the exact bytes of the file at path, as a
// `sha-256:<hex>` string.
func File(path string) (string, error) {
	b, err := os.ReadFile(path) //nolint:gosec // path is a CLI-supplied artifact file; reading arbitrary paths is the tool's purpose
	if err != nil {
		return "", fmt.Errorf("read %s: %w", path, err)
	}
	return Bytes(b), nil
}
