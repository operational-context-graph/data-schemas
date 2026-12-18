package release

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestBindSelectors_InjectsRevisions binds an authored descriptor's sourceSchema
// and transformation targetSchema to the release's resolved revisions.
func TestBindSelectors_InjectsRevisions(t *testing.T) {
	authored := []byte(`{
		"sourceSchema": {"id": "netbox-device"},
		"programs": {
			"transformations": [
				{"targetSchema": {"id": "edge"}, "programRef": "transformation.json"}
			]
		}
	}`)
	revByType := map[string]string{"netbox-device": "rev-0001", "edge": "rev-0002"}
	programDigests := map[string]string{"transformation.json": "sha-256:abc"}

	bound, err := BindSelectors(authored, revByType, programDigests)
	require.NoError(t, err)

	var doc map[string]any
	require.NoError(t, json.Unmarshal(bound, &doc))
	source := doc["sourceSchema"].(map[string]any)
	assert.Equal(t, "rev-0001", source["revision"], "sourceSchema bound to its revision")
	transformations := doc["programs"].(map[string]any)["transformations"].([]any)
	target := transformations[0].(map[string]any)["targetSchema"].(map[string]any)
	assert.Equal(t, "rev-0002", target["revision"], "targetSchema bound to its revision")
}

// TestBindSelectors_InjectsProgramDigests binds the computed digest into the
// condition and each transformation program binding, keyed by programRef.
func TestBindSelectors_InjectsProgramDigests(t *testing.T) {
	authored := []byte(`{
		"sourceSchema": {"id": "netbox-device"},
		"programs": {
			"condition": {"programRef": "condition.cel"},
			"transformations": [
				{"targetSchema": {"id": "edge"}, "programRef": "transformation.json"}
			]
		}
	}`)
	revByType := map[string]string{"netbox-device": "rev-0001", "edge": "rev-0002"}
	programDigests := map[string]string{
		"condition.cel":       "sha-256:cond",
		"transformation.json": "sha-256:trans",
	}

	bound, err := BindSelectors(authored, revByType, programDigests)
	require.NoError(t, err)

	var doc map[string]any
	require.NoError(t, json.Unmarshal(bound, &doc))
	programs := doc["programs"].(map[string]any)
	condition := programs["condition"].(map[string]any)
	assert.Equal(t, "sha-256:cond", condition["programDigest"], "condition programDigest injected")
	transformations := programs["transformations"].([]any)
	transformation := transformations[0].(map[string]any)
	assert.Equal(t, "sha-256:trans", transformation["programDigest"], "transformation programDigest injected")
}

// TestBindSelectors_MissingProgramDigest fails when a program binding's
// programRef has no computed digest.
func TestBindSelectors_MissingProgramDigest(t *testing.T) {
	authored := []byte(`{
		"sourceSchema": {"id": "netbox-device"},
		"programs": {
			"transformations": [
				{"targetSchema": {"id": "edge"}, "programRef": "transformation.json"}
			]
		}
	}`)
	revByType := map[string]string{"netbox-device": "rev-0001", "edge": "rev-0002"}

	_, err := BindSelectors(authored, revByType, map[string]string{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no computed digest")
}

// TestBindSelectors_UnresolvedRef fails when a schema reference id is not among
// the release's schema revisions, so binding cannot resolve it.
func TestBindSelectors_UnresolvedRef(t *testing.T) {
	authored := []byte(`{
		"sourceSchema": {"id": "missing"},
		"programs": {"transformations": [{"targetSchema": {"id": "edge"}, "programRef": "transformation.json"}]}
	}`)
	_, err := BindSelectors(authored, map[string]string{"edge": "rev-0002"}, map[string]string{"transformation.json": "sha-256:abc"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "does not resolve to a schema revision")
}

// TestSchemaRevisions_OnlySchemas maps schema artifactType to revision and omits
// context and source-mapping artifacts.
func TestSchemaRevisions_OnlySchemas(t *testing.T) {
	m := buildManifest(t)
	rev := SchemaRevisions(m)
	require.NotEmpty(t, rev)
	for _, a := range m.Artifacts {
		got, present := rev[a.ArtifactType]
		if a.Kind == "schema" {
			assert.True(t, present, "schema %s present", a.ArtifactType)
			assert.Equal(t, a.ArtifactRevision, got)
		}
	}
	// A source mapping id is not a schema revision key unless a schema shares it.
	assert.NotContains(t, rev, "device-hosts-load-balancer")
}
