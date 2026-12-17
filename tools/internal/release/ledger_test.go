package release

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// counterLedger is an empty ledger whose minter returns rev-1, rev-2, ...
func counterLedger() *Ledger {
	l := &Ledger{FormatVersion: ledgerFormatVersion}
	l.rebuildIndex()
	n := 0
	l.SetMinter(func() (string, error) {
		n++
		return fmt.Sprintf("rev-%d", n), nil
	})
	return l
}

func TestLedger_ResolveRule(t *testing.T) {
	l := counterLedger()

	// Absent -> mint, createdUnder = this release, changed.
	rev, created, changed, err := l.Resolve("schema", "device", "sha-256:aaa", "0.1.0")
	require.NoError(t, err)
	assert.Equal(t, "rev-1", rev)
	assert.Equal(t, "0.1.0", created)
	assert.True(t, changed)

	// Present, digest unchanged -> reuse revision and createdUnder, not changed.
	rev2, created2, changed2, err := l.Resolve("schema", "device", "sha-256:aaa", "0.2.0")
	require.NoError(t, err)
	assert.Equal(t, "rev-1", rev2, "unchanged digest reuses the revision")
	assert.Equal(t, "0.1.0", created2, "createdUnder stays the first release")
	assert.False(t, changed2)

	// Present, digest changed -> new revision, createdUnder = the new release.
	rev3, created3, changed3, err := l.Resolve("schema", "device", "sha-256:bbb", "0.2.0")
	require.NoError(t, err)
	assert.Equal(t, "rev-2", rev3, "changed digest mints a new revision")
	assert.Equal(t, "0.2.0", created3)
	assert.True(t, changed3)

	// A different artifact gets its own revision.
	rev4, _, _, err := l.Resolve("context", "device", "sha-256:ccc", "0.2.0")
	require.NoError(t, err)
	assert.Equal(t, "rev-3", rev4)
}

func TestLedger_LoadMissingIsEmpty(t *testing.T) {
	l, err := LoadLedger(filepath.Join(t.TempDir(), "does-not-exist.json"))
	require.NoError(t, err)
	assert.Empty(t, l.Artifacts)
	assert.Equal(t, ledgerFormatVersion, l.FormatVersion)
	// A fresh ledger can still mint (default minter wired).
	rev, _, _, err := l.Resolve("schema", "x", "sha-256:aaa", "0.1.0")
	require.NoError(t, err)
	assert.NotEmpty(t, rev)
}

func TestLedger_RoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "revisions.json")

	l := counterLedger()
	_, _, _, err := l.Resolve("schema", "device", "sha-256:aaa", "0.1.0")
	require.NoError(t, err)
	_, _, _, err = l.Resolve("context", "load-balancer", "sha-256:bbb", "0.1.0")
	require.NoError(t, err)
	b, err := l.Marshal()
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, b, 0o600))

	reloaded, err := LoadLedger(path)
	require.NoError(t, err)
	// Unchanged bytes reuse the stored revision after a reload.
	rev, created, changed, err := reloaded.Resolve("schema", "device", "sha-256:aaa", "0.2.0")
	require.NoError(t, err)
	assert.Equal(t, "rev-1", rev)
	assert.Equal(t, "0.1.0", created)
	assert.False(t, changed)
}

func TestLedger_MarshalDeterministic(t *testing.T) {
	mk := func() *Ledger {
		l := counterLedger()
		// Insert out of sorted order; Marshal must sort.
		_, _, _, err := l.Resolve("schema", "load-balancer", "sha-256:bbb", "0.1.0")
		require.NoError(t, err)
		_, _, _, err = l.Resolve("schema", "device", "sha-256:aaa", "0.1.0")
		require.NoError(t, err)
		return l
	}
	a, err := mk().Marshal()
	require.NoError(t, err)
	b, err := mk().Marshal()
	require.NoError(t, err)
	assert.Equal(t, a, b, "ledger marshal must be deterministic and sorted")
}

func TestLedger_RecordAndReloadPreviousRelease(t *testing.T) {
	path := filepath.Join(t.TempDir(), "revisions.json")
	l := counterLedger()
	assert.Nil(t, l.Prior(), "a fresh ledger has no predecessor")

	_, _, _, err := l.Resolve("schema", "device", "sha-256:aaa", "0.1.0")
	require.NoError(t, err)
	l.RecordRelease("0.1.0", "sha-256:manifestdigest")
	b, err := l.Marshal()
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, b, 0o600))

	reloaded, err := LoadLedger(path)
	require.NoError(t, err)
	require.NotNil(t, reloaded.Prior())
	assert.Equal(t, "0.1.0", reloaded.Prior().SchemaVersion)
	assert.Equal(t, "sha-256:manifestdigest", reloaded.Prior().ManifestDigest)
}

func TestLedger_RejectsUnknownFormatVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "revisions.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"formatVersion":"2.0.0","artifacts":[]}`), 0o600))
	_, err := LoadLedger(path)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "formatVersion")
}

func TestLedger_ResolveToleratesDirectConstruction(t *testing.T) {
	// A Ledger built directly (nil index) must not panic in Resolve.
	l := &Ledger{}
	assert.NotPanics(t, func() {
		_, _, _, _ = l.Resolve("schema", "device", "sha-256:aaa", "0.1.0")
	})
}

// TestLedger_ResolvePropagatesMintError confirms a minter error surfaces from
// Resolve rather than panicking (the ulid.New overflow path).
func TestLedger_ResolvePropagatesMintError(t *testing.T) {
	l := &Ledger{FormatVersion: ledgerFormatVersion}
	l.rebuildIndex()
	l.SetMinter(func() (string, error) {
		return "", fmt.Errorf("monotonic overflow")
	})
	_, _, _, err := l.Resolve("schema", "device", "sha-256:aaa", "0.1.0")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "monotonic overflow")
}
