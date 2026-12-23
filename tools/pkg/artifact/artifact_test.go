package artifact

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	abs, err := filepath.Abs(filepath.Join("..", "..", ".."))
	require.NoError(t, err)
	return abs
}

func TestDiscover_DerivesIdentity(t *testing.T) {
	arts, err := Discover(filepath.Join(repoRoot(t), "artifacts"))
	require.NoError(t, err)

	byType := map[string]Artifact{}
	for _, a := range arts {
		key := string(a.Kind) + ":" + a.Meta.ArtifactType
		byType[key] = a
	}

	// Schema identity: artifactType from $id, schemaClass from x-schema-class.
	cases := []struct {
		key, class string
	}{
		{"schema:device", "entity-type"},
		{"schema:load-balancer", "entity-type"},
		{"schema:lb-guest", "entity-type"},
		{"schema:edge", "edge-type"},
		{"schema:netbox-device", "source-record"},
	}
	for _, c := range cases {
		a, ok := byType[c.key]
		require.True(t, ok, "missing %s", c.key)
		assert.Equal(t, c.class, a.Meta.SchemaClass, "%s class", c.key)
	}

	// Context identity: artifactType from x-describes (the schema $id it
	// annotates), no schemaClass.
	ctx, ok := byType["context:load-balancer"]
	require.True(t, ok, "missing context:load-balancer")
	assert.Empty(t, ctx.Meta.SchemaClass)
	assert.Equal(t, "https://operational-context-graph.dev/schema/load-balancer", ctx.Meta.Describes)
}

func TestDiscoverContext_RejectsMissingDescribes(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "context.yaml")
	require.NoError(t, os.WriteFile(path, []byte("\"@context\":\n  name: \"schema:name\"\n"), 0o600))

	_, err := discoverContext(dir, path)
	require.Error(t, err)
	assert.Contains(t, err.Error(), DescribesKey)
}

func TestDiscoverContext_RejectsNonSchemaDescribes(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "context.yaml")
	require.NoError(t, os.WriteFile(path, []byte(
		"x-describes: \"https://example.com/not-a-schema\"\n\"@context\":\n  name: \"schema:name\"\n"), 0o600))

	_, err := discoverContext(dir, path)
	require.Error(t, err)
	assert.Contains(t, err.Error(), DescribesKey)
}

func TestDiscoverSchema_RejectsMissingClass(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "schema.yaml")
	require.NoError(t, os.WriteFile(path, []byte(
		"$schema: \"https://json-schema.org/draft/2020-12/schema\"\n"+
			"$id: \"https://operational-context-graph.dev/schema/widget\"\n"+
			"type: object\n"), 0o600))

	_, err := discoverSchema(dir, path)
	require.Error(t, err)
	assert.Contains(t, err.Error(), SchemaClassKey)
}

func TestDiscoverSchema_RejectsInvalidClass(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "schema.yaml")
	require.NoError(t, os.WriteFile(path, []byte(
		"$schema: \"https://json-schema.org/draft/2020-12/schema\"\n"+
			"$id: \"https://operational-context-graph.dev/schema/widget\"\n"+
			"x-schema-class: not-a-class\n"+
			"type: object\n"), 0o600))

	_, err := discoverSchema(dir, path)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid")
}

func TestDiscoverSchema_DerivesArtifactTypeFromID(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "schema.yaml")
	require.NoError(t, os.WriteFile(path, []byte(
		"$schema: \"https://json-schema.org/draft/2020-12/schema\"\n"+
			"$id: \"https://operational-context-graph.dev/schema/compute-node\"\n"+
			"x-schema-class: entity-type\n"+
			"x-store:\n  - data-center-inventory\n"+
			"type: object\n"), 0o600))

	a, err := discoverSchema(dir, path)
	require.NoError(t, err)
	assert.Equal(t, "compute-node", a.Meta.ArtifactType)
	assert.Equal(t, "entity-type", a.Meta.SchemaClass)
	assert.Equal(t, []string{"data-center-inventory"}, a.Meta.Stores)
}

func TestDiscoverSchema_RejectsCanonicalMissingStore(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "schema.yaml")
	require.NoError(t, os.WriteFile(path, []byte(
		"$schema: \"https://json-schema.org/draft/2020-12/schema\"\n"+
			"$id: \"https://operational-context-graph.dev/schema/widget\"\n"+
			"x-schema-class: entity-type\n"+
			"type: object\n"), 0o600))

	_, err := discoverSchema(dir, path)
	require.Error(t, err)
	assert.Contains(t, err.Error(), StoreKey)
}

func TestDiscoverSchema_RejectsSourceRecordWithStore(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "schema.yaml")
	require.NoError(t, os.WriteFile(path, []byte(
		"$schema: \"https://json-schema.org/draft/2020-12/schema\"\n"+
			"$id: \"https://operational-context-graph.dev/schema/widget\"\n"+
			"x-schema-class: source-record\n"+
			"x-store:\n  - data-center-inventory\n"+
			"type: object\n"), 0o600))

	_, err := discoverSchema(dir, path)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "forbidden")
}

func TestDiscoverSchema_RejectsInvalidStore(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "schema.yaml")
	require.NoError(t, os.WriteFile(path, []byte(
		"$schema: \"https://json-schema.org/draft/2020-12/schema\"\n"+
			"$id: \"https://operational-context-graph.dev/schema/widget\"\n"+
			"x-schema-class: entity-type\n"+
			"x-store:\n  - not-a-real-store\n"+
			"type: object\n"), 0o600))

	_, err := discoverSchema(dir, path)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid store")
}

func TestValidClass_SetIsEntityEdgeSourceRecord(t *testing.T) {
	// The maintained schema-class set is exactly these three.
	for _, c := range []string{"entity-type", "edge-type", "source-record"} {
		assert.True(t, ValidClass(c), "%q must be a valid class", c)
	}
	// Classes not in the set MUST be rejected.
	for _, c := range []string{"telemetry-type", "identifier-type", "not-a-class", ""} {
		assert.False(t, ValidClass(c), "%q must NOT be a valid class", c)
	}
}
