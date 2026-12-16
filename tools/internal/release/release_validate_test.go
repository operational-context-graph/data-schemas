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
				{"targetSchema": {"id": "edge"}}
			]
		}
	}`)
	revByType := map[string]string{"netbox-device": "rev-0001", "edge": "rev-0002"}

	bound, err := BindSelectors(authored, revByType)
	require.NoError(t, err)

	var doc map[string]any
	require.NoError(t, json.Unmarshal(bound, &doc))
	source := doc["sourceSchema"].(map[string]any)
	assert.Equal(t, "rev-0001", source["revision"], "sourceSchema bound to its revision")
	transformations := doc["programs"].(map[string]any)["transformations"].([]any)
	target := transformations[0].(map[string]any)["targetSchema"].(map[string]any)
	assert.Equal(t, "rev-0002", target["revision"], "targetSchema bound to its revision")
}

// TestBindSelectors_UnresolvedRef fails when a schema reference id is not among
// the release's schema revisions, so binding cannot resolve it.
func TestBindSelectors_UnresolvedRef(t *testing.T) {
	authored := []byte(`{
		"sourceSchema": {"id": "missing"},
		"programs": {"transformations": [{"targetSchema": {"id": "edge"}}]}
	}`)
	_, err := BindSelectors(authored, map[string]string{"edge": "rev-0002"})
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
