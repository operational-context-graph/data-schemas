package release

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	schemaartifact "github.com/operational-context-graph/operational-context-graph/services/schema-registry/pkg/schema-artifacts/artifact"
	sourcemapping "github.com/operational-context-graph/operational-context-graph/services/schema-registry/pkg/schema-artifacts/source-mapping"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	abs, err := filepath.Abs(filepath.Join("..", "..", ".."))
	require.NoError(t, err)
	return abs
}

func testSource() Source {
	return Source{Repository: "https://example.org/repo", Commit: "0123456789abcdef0123456789abcdef01234567"}
}

func build(t *testing.T) Input {
	t.Helper()
	in, err := Build(filepath.Join(repoRoot(t), "artifacts"), "0.1.0", testSource())
	require.NoError(t, err)
	return in
}

func TestBuild_Shape(t *testing.T) {
	in := build(t)
	assert.Equal(t, "0.1.0", in.FormatVersion)
	assert.Equal(t, "0.1.0", in.SchemaVersion)
	require.NotEmpty(t, in.Artifacts)

	byKey := map[string]Artifact{}
	for _, a := range in.Artifacts {
		byKey[a.Kind+":"+a.ArtifactType] = a
	}

	// A schema entry: has class, schema media type, a digest, no resources.
	dev, ok := byKey["schema:device"]
	require.True(t, ok)
	assert.Equal(t, "entity-type", dev.SchemaClass)
	assert.Equal(t, schemaartifact.SchemaMediaType, dev.Payload.MediaType)
	assert.Regexp(t, `^sha-256:[0-9a-f]{64}$`, dev.Payload.Digest)
	assert.Positive(t, dev.Payload.Size)
	assert.Empty(t, dev.Resources)

	// A source-mapping entry: descriptor payload + two program resources + deps.
	sm, ok := byKey["source-mapping:device"]
	require.True(t, ok)
	assert.Equal(t, sourcemapping.DescriptorMediaType, sm.Payload.MediaType)
	require.Len(t, sm.Resources, 2)
	for _, r := range sm.Resources {
		assert.Equal(t, string(schemaartifact.ResourceRoleProgram), r.Role)
		assert.Regexp(t, `^sha-256:[0-9a-f]{64}$`, r.Digest)
	}
	// Dependencies include the source schema and the target schema.
	deps := map[string]bool{}
	for _, d := range sm.Dependencies {
		deps[d.ArtifactType] = true
	}
	assert.True(t, deps["netbox-device"], "source schema dependency")
	assert.True(t, deps["device"], "target schema dependency")
}

func TestBuild_Deterministic(t *testing.T) {
	a, err := build(t).Marshal()
	require.NoError(t, err)
	b, err := build(t).Marshal()
	require.NoError(t, err)
	assert.Equal(t, a, b, "release input must be deterministic")
}

func TestBuild_NoRegistryOwnedFields(t *testing.T) {
	b, err := build(t).Marshal()
	require.NoError(t, err)
	s := string(b)
	// Registry-owned fields must NOT appear in the authoring-side input.
	assert.NotContains(t, s, "artifactRevision")
	assert.NotContains(t, s, "canonicalUri")
	assert.NotContains(t, s, "createdUnderSchemaVersion")
}

func TestBuild_RejectsBadVersion(t *testing.T) {
	_, err := Build(filepath.Join(repoRoot(t), "artifacts"), "1.0", testSource())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "MAJOR.MINOR.PATCH")
}

func TestBuild_RequiresSource(t *testing.T) {
	_, err := Build(filepath.Join(repoRoot(t), "artifacts"), "0.1.0", Source{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "repository and commit")
}

func TestCheckProgramRef(t *testing.T) {
	bad := []string{"", "/etc/passwd", "../x", "a/../b", "a//b", `a\b`, "..", "./x"}
	for _, r := range bad {
		assert.Error(t, CheckProgramRef(r), "want error for %q", r)
	}
	good := []string{"condition.cel", "transformation.json", "sub/dir/prog.json"}
	for _, r := range good {
		assert.NoError(t, CheckProgramRef(r), "want no error for %q", r)
	}
}

func TestBuild_RejectsDuplicateIdentity(t *testing.T) {
	root := t.TempDir()
	// Two schemas whose $id segment is the same yield the same (kind,
	// artifactType). The release must reject this rather than let them collide
	// in the manifest's revision index and canonicalUri.
	schema := func(sub string) {
		dir := filepath.Join(root, "schema", sub)
		require.NoError(t, os.MkdirAll(dir, 0o750))
		body := "" +
			"$id: \"https://operational-context-graph.dev/schema/dup\"\n" +
			"$schema: \"https://json-schema.org/draft/2020-12/schema\"\n" +
			"x-schema-class: entity-type\n" +
			"x-store: [data-center-inventory]\n" +
			"type: object\n"
		require.NoError(t, os.WriteFile(filepath.Join(dir, "schema.yaml"), []byte(body), 0o600))
	}
	schema("a")
	schema("b")

	_, err := Build(root, "0.1.0", testSource())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "duplicate artifact identity")
}
