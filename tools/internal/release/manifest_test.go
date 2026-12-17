package release

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testLedger is an empty ledger with a deterministic counter minter, so tests
// get stable, predictable revisions.
func testLedger() *Ledger {
	l := &Ledger{FormatVersion: ledgerFormatVersion}
	l.rebuildIndex()
	n := 0
	l.SetMinter(func() (string, error) {
		n++
		return fmt.Sprintf("rev-%04d", n), nil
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
	// The release manifest is validated through the schema-artifacts validator
	// (his manifest.Validate / Artifact.Validate), exercised end to end by the
	// bundle package's Build tests, which supply the derived content bytes. The
	// local release-manifest meta-schema is removed; his validator is authoritative.
	t.Skip("covered by internal/bundle Build tests via release.Validate")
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

// TestBuildManifest_CanonicalURIPathShape locks the canonicalUri path to
// /v1/resources/{kind}/{artifactType}/{revision}, the exact form the Schema
// Registry's ValidateCanonicalURI requires. A bare Contains(revision) check would
// still pass the old /resources/ form that omitted /v1.
func TestBuildManifest_CanonicalURIPathShape(t *testing.T) {
	m := buildManifest(t)
	re := regexp.MustCompile(`^https://[^/]+/v1/resources/[^/]+/[^/]+/[^/]+$`)
	for _, a := range m.Artifacts {
		assert.Regexp(t, re, a.CanonicalURI, "%s canonicalUri path shape", a.ArtifactType)
		want := "https://operational-context-graph.dev/v1/resources/" +
			a.Kind + "/" + a.ArtifactType + "/" + a.ArtifactRevision
		assert.Equal(t, want, a.CanonicalURI, "%s canonicalUri", a.ArtifactType)
	}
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

func TestBuildManifest_ContextWithoutSchemaFails(t *testing.T) {
	// A context with no matching schema in the release. Built as a minimal input so
	// only the binding closure check can fire (a real artifact set would also trip
	// the dependency closure check first).
	in := Input{
		FormatVersion: "0.1.0",
		SchemaVersion: "0.1.0",
		Source:        testSource(),
		Artifacts: []Artifact{{
			Kind:         "context",
			ArtifactType: "orphan",
			Payload:      Byte{MediaType: "application/ld+json", Digest: "sha-256:" + "0", Size: 1, BundlePath: "context/orphan/context.json"},
			Resources:    []Resource{},
			Dependencies: []Dependency{},
		}},
	}

	_, err := BuildManifest(in, ManifestOptions{
		SchemaVersion:  "0.1.0",
		Source:         testSource(),
		RegistryOrigin: "https://operational-context-graph.dev",
		FormatSchemaID: "https://operational-context-graph.dev/meta/schema-release-manifest",
		Ledger:         testLedger(),
	})
	require.Error(t, err, "a context whose schema is not selected must fail the release")
	assert.Contains(t, err.Error(), "not selected in this release")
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

// TestBuildManifest_RejectsNonAdvancingSchemaVersion confirms a non-initial
// release must advance the schemaVersion past its predecessor's.
func TestBuildManifest_RejectsNonAdvancingSchemaVersion(t *testing.T) {
	in := build(t)
	mkOpts := func(l *Ledger, version string) ManifestOptions {
		return ManifestOptions{
			SchemaVersion:  version,
			Source:         testSource(),
			RegistryOrigin: "https://operational-context-graph.dev",
			FormatSchemaID: "https://operational-context-graph.dev/meta/schema-release-manifest",
			Ledger:         l,
		}
	}

	cases := []struct {
		name    string
		version string
		wantErr bool
	}{
		{"equal to predecessor", "0.2.0", true},
		{"earlier than predecessor", "0.1.9", true},
		{"advances predecessor", "0.2.1", false},
		{"advances minor", "0.3.0", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			l := testLedger()
			l.RecordRelease("0.2.0", "sha-256:abc123")
			_, err := BuildManifest(in, mkOpts(l, tc.version))
			if tc.wantErr {
				require.Error(t, err)
				assert.Contains(t, err.Error(), "does not advance past the previous release")
			} else {
				require.NoError(t, err)
			}
		})
	}

	// The first release (nil predecessor) is never rejected on version grounds.
	_, err := BuildManifest(in, mkOpts(testLedger(), "0.1.0"))
	require.NoError(t, err)
}

func TestCompareSemver(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"0.1.0", "0.1.0", 0},
		{"0.2.0", "0.1.9", 1},
		{"0.1.9", "0.2.0", -1},
		{"1.0.0", "0.9.9", 1},
		{"0.1.0", "0.1.1", -1},
		{"10.0.0", "9.0.0", 1}, // numeric, not lexical
	}
	for _, tc := range cases {
		got, err := compareSemver(tc.a, tc.b)
		require.NoError(t, err)
		assert.Equal(t, tc.want, got, "compareSemver(%q, %q)", tc.a, tc.b)
	}

	_, err := compareSemver("1.0", "1.0.0")
	assert.Error(t, err)
}

func TestDedupURICatalog(t *testing.T) {
	// Adjacent duplicates with the same revision collapse to one.
	in := []URICatalogEntry{
		{URI: "https://x/a", ArtifactRevision: "r1"},
		{URI: "https://x/a", ArtifactRevision: "r1"},
		{URI: "https://x/b", ArtifactRevision: "r2"},
	}
	out, err := dedupURICatalog(in)
	require.NoError(t, err)
	assert.Len(t, out, 2)
	assert.Equal(t, "https://x/a", out[0].URI)
	assert.Equal(t, "https://x/b", out[1].URI)

	// Same URI, different revision is a conflict.
	_, err = dedupURICatalog([]URICatalogEntry{
		{URI: "https://x/a", ArtifactRevision: "r1"},
		{URI: "https://x/a", ArtifactRevision: "r2"},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "conflicting revisions")
}
