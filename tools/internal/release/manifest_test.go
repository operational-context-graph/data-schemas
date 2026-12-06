package release

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/operational-context-graph/data-schemas/tools/pkg/validate"
)

// testLedger is an empty ledger with a deterministic counter minter, so tests
// get stable, predictable revisions.
func testLedger() *Ledger {
	l := &Ledger{FormatVersion: ledgerFormatVersion}
	l.rebuildIndex()
	n := 0
	l.SetMinter(func() string {
		n++
		return fmt.Sprintf("rev-%04d", n)
	})
	return l
}

func buildManifest(t *testing.T) Manifest {
	t.Helper()
	in := build(t)
	m, err := BuildManifest(in, ManifestOptions{
		SchemaVersion:  "0.1.0",
		Source:         testSource(),
		RegistryOrigin: "https://operational-context-graph.dev",
		FormatSchemaID: "https://operational-context-graph.dev/meta/schema-release-manifest",
		Ledger:         testLedger(),
	})
	require.NoError(t, err)
	return m
}

func TestBuildManifest_ValidatesAgainstMetaSchema(t *testing.T) {
	m := buildManifest(t)
	raw, err := m.JCS()
	require.NoError(t, err)

	var instance any
	require.NoError(t, json.Unmarshal(raw, &instance))

	metaPath := filepath.Join(repoRoot(t), "schemas", "release-manifest.schema.json")
	mb, err := os.ReadFile(metaPath) //nolint:gosec // test reads the repo's committed meta-schema
	require.NoError(t, err)
	var meta any
	require.NoError(t, json.Unmarshal(mb, &meta))

	err = validate.MetaSchemaValidate(meta, instance, "release-manifest")
	assert.NoError(t, err, "generated manifest must validate against the v0.1.0 meta-schema")
}

func TestBuildManifest_FirstReleaseShape(t *testing.T) {
	m := buildManifest(t)
	assert.Equal(t, "0.1.0", m.FormatVersion)
	assert.Equal(t, "0.1.0", m.SchemaVersion)
	assert.Nil(t, m.PreviousRelease, "first release has null previousRelease")
	assert.Nil(t, m.Changes, "changes is deferred and omitted")
	assert.NotEmpty(t, m.Artifacts)

	for _, a := range m.Artifacts {
		assert.NotEmpty(t, a.ArtifactRevision, "%s revision", a.ArtifactType)
		assert.Equal(t, "0.1.0", a.CreatedUnderSchemaVersion)
		assert.Contains(t, a.CanonicalURI, a.ArtifactRevision)
		// The revision is an opaque ledger-minted label, NOT the content digest.
		assert.NotEqual(t, digestHexOf(a.Payload.Digest), a.ArtifactRevision,
			"revision must not be the digest hex (the Schema Registry: revision != digest)")
		if a.Kind == "schema" {
			assert.NotEmpty(t, a.SchemaClass)
		}
		if a.Kind == "source-mapping" {
			assert.Equal(t, "0.1.0", a.TargetSchemaVersion)
		}
	}
}

// digestHexOf is the test's own copy of the old digest-hex derivation, kept only
// to assert the revision is NOT that value.
func digestHexOf(d string) string {
	const prefix = "sha-256:"
	if len(d) > len(prefix) && d[:len(prefix)] == prefix {
		return d[len(prefix):]
	}
	return d
}

func TestBuildManifest_Deterministic(t *testing.T) {
	a, err := buildManifest(t).JCS()
	require.NoError(t, err)
	b, err := buildManifest(t).JCS()
	require.NoError(t, err)
	assert.Equal(t, a, b, "JCS manifest must be byte-identical on rebuild")
}

func TestBuildManifest_Bindings(t *testing.T) {
	m := buildManifest(t)
	// The load-balancer context binds to the load-balancer schema.
	require.NotEmpty(t, m.SchemaContextBindings)
	revByType := map[string]string{}
	for _, a := range m.Artifacts {
		if a.Kind == "schema" {
			revByType[a.ArtifactType] = a.ArtifactRevision
		}
	}
	found := false
	for _, b := range m.SchemaContextBindings {
		if b.SchemaRevision == revByType["load-balancer"] {
			found = true
			assert.NotEmpty(t, b.ContextRevisions)
		}
	}
	assert.True(t, found, "a binding for the load-balancer schema revision")
}

func TestBuildManifest_StorageCatalog(t *testing.T) {
	m := buildManifest(t)
	require.NotEmpty(t, m.StorageCatalog, "canonical schemas must have storage entries")

	byType := map[string][]string{}
	for _, s := range m.StorageCatalog {
		assert.Equal(t, "schema", s.Kind)
		byType[s.ArtifactType] = s.Stores
	}
	// Canonical schemas map to data-center-inventory.
	assert.Equal(t, []string{"data-center-inventory"}, byType["device"])
	assert.Equal(t, []string{"data-center-inventory"}, byType["edge"])
	// The source-record schema MUST NOT appear in the storage catalog.
	_, present := byType["netbox-device"]
	assert.False(t, present, "source-record schema must not have a storage entry")
}

func TestBuildManifest_RequiresRegistryOrigin(t *testing.T) {
	_, err := BuildManifest(build(t), ManifestOptions{SchemaVersion: "0.1.0", Source: testSource()})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "registry origin")
}

func TestBuildManifest_RequiresLedger(t *testing.T) {
	_, err := BuildManifest(build(t), ManifestOptions{
		SchemaVersion:  "0.1.0",
		Source:         testSource(),
		RegistryOrigin: "https://operational-context-graph.dev",
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "ledger")
}

func TestBuildManifest_RevisionStableWhileUnchanged(t *testing.T) {
	in := build(t)
	opts := func(l *Ledger) ManifestOptions {
		return ManifestOptions{
			SchemaVersion:  "0.1.0",
			Source:         testSource(),
			RegistryOrigin: "https://operational-context-graph.dev",
			FormatSchemaID: "https://operational-context-graph.dev/meta/schema-release-manifest",
			Ledger:         l,
		}
	}
	// A SHARED ledger carried across two releases keeps revisions stable when the
	// bytes do not change.
	l := testLedger()
	m1, err := BuildManifest(in, opts(l))
	require.NoError(t, err)
	m2, err := BuildManifest(in, opts(l)) // same ledger, same bytes
	require.NoError(t, err)

	rev1 := map[string]string{}
	for _, a := range m1.Artifacts {
		rev1[a.Kind+"/"+a.ArtifactType] = a.ArtifactRevision
	}
	for _, a := range m2.Artifacts {
		assert.Equal(t, rev1[a.Kind+"/"+a.ArtifactType], a.ArtifactRevision,
			"%s revision must be stable across a no-change rebuild", a.ArtifactType)
	}
}

func TestBuildManifest_PreviousReleaseFromLedger(t *testing.T) {
	in := build(t)
	l := testLedger()
	opts := ManifestOptions{
		SchemaVersion:  "0.2.0",
		Source:         testSource(),
		RegistryOrigin: "https://operational-context-graph.dev",
		FormatSchemaID: "https://operational-context-graph.dev/meta/schema-release-manifest",
		Ledger:         l,
	}

	// First build: no predecessor -> previousRelease null.
	m1, err := BuildManifest(in, opts)
	require.NoError(t, err)
	assert.Nil(t, m1.PreviousRelease, "first release points at no predecessor")

	// Record a release, then build again: previousRelease is the recorded pointer.
	l.RecordRelease("0.1.0", "sha-256:abc123")
	m2, err := BuildManifest(in, opts)
	require.NoError(t, err)
	require.NotNil(t, m2.PreviousRelease, "later release MUST identify its predecessor")
	assert.Equal(t, "0.1.0", m2.PreviousRelease.SchemaVersion)
	assert.Equal(t, "sha-256:abc123", m2.PreviousRelease.ManifestDigest)
}
