package validate

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func baseSchema() map[string]any {
	return map[string]any{
		"$schema":        "https://json-schema.org/draft/2020-12/schema",
		"$id":            "https://operational-context-graph.dev/schema/widget",
		"x-schema-class": "entity-type",
		"type":           "object",
	}
}

func TestValidateSchema_Accepts(t *testing.T) {
	assert.NoError(t, SchemaArtifactSchemaValidator{}.ValidateSchema(baseSchema()))
}

func TestValidateSchema_RejectsMissingClass(t *testing.T) {
	s := baseSchema()
	delete(s, "x-schema-class")
	err := SchemaArtifactSchemaValidator{}.ValidateSchema(s)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "x-schema-class")
}

func TestValidateSchema_RejectsInvalidClass(t *testing.T) {
	s := baseSchema()
	s["x-schema-class"] = "not-a-class"
	err := SchemaArtifactSchemaValidator{}.ValidateSchema(s)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid")
}

func TestValidateSchema_RejectsWrongIDBase(t *testing.T) {
	s := baseSchema()
	s["$id"] = "https://evil.example/schema/widget"
	err := SchemaArtifactSchemaValidator{}.ValidateSchema(s)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "repository base")
}

func TestValidateSchema_RejectsMissingID(t *testing.T) {
	s := baseSchema()
	delete(s, "$id")
	err := SchemaArtifactSchemaValidator{}.ValidateSchema(s)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "$id")
}

func TestValidateSchema_RejectsInvalidBody(t *testing.T) {
	s := baseSchema()
	s["type"] = 123 // type must be a string or array of strings
	err := SchemaArtifactSchemaValidator{}.ValidateSchema(s)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "payload format")
}

func TestValidateContext_Accepts(t *testing.T) {
	doc := map[string]any{
		"@context": map[string]any{
			"ocg": "https://operational-context-graph.dev/vocab#",
		},
	}
	assert.NoError(t, SchemaArtifactContextValidator{}.ValidateContext(doc))
}

func TestValidateContext_RejectsMissingContext(t *testing.T) {
	err := SchemaArtifactContextValidator{}.ValidateContext(map[string]any{"foo": "bar"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "@context")
}
