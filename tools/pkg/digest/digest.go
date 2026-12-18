// Package digest computes content digests over exact file bytes.
package digest

import (
	"crypto/sha256"
	"encoding/hex"
)

// Prefix is the algorithm label written before a hex digest, matching the
// descriptor format `sha-256:<hex>`.
const Prefix = "sha-256:"

// Bytes returns the SHA-256 of b as a `sha-256:<hex>` string.
func Bytes(b []byte) string {
	sum := sha256.Sum256(b)
	return Prefix + hex.EncodeToString(sum[:])
}
