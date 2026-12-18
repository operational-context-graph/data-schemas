package validate

import (
	"encoding/json"
	"fmt"
	"strings"

	schemaartifact "github.com/operational-context-graph/operational-context-graph/services/schema-registry/pkg/schema-artifacts/artifact"

	"github.com/operational-context-graph/data-schemas/tools/pkg/artifact"
)

// SchemaArtifactSchemaValidator implements SchemaValidator with the Schema Registry's
// schema-artifacts package. It keeps this repo's identity checks ($id base and
// x-schema-class, which that package does not know about) and delegates the
// JSON Schema (Draft 2020-12) format check to artifact.ValidatePayloadFormat.
type SchemaArtifactSchemaValidator struct{}

// ValidateSchema asserts doc declares an $id under the repository base and a
// valid x-schema-class, then validates the JSON Schema format offline via the
// schema-artifacts package.
func (SchemaArtifactSchemaValidator) ValidateSchema(doc any) error {
	m, ok := doc.(map[string]any)
	if !ok {
		return fmt.Errorf("schema is not a JSON object")
	}
	id, has := m["$id"].(string)
	if !has || id == "" {
		return fmt.Errorf("schema is missing $id")
	}
	if !strings.HasPrefix(id, artifact.IDBase) {
		return fmt.Errorf("schema $id %q must start with the repository base %q", id, artifact.IDBase)
	}
	class, ok := m[artifact.SchemaClassKey].(string)
	if !ok || class == "" {
		return fmt.Errorf("schema is missing %s", artifact.SchemaClassKey)
	}
	if !artifact.ValidClass(class) {
		return fmt.Errorf("invalid %s %q", artifact.SchemaClassKey, class)
	}

	payload, err := json.Marshal(doc)
	if err != nil {
		return fmt.Errorf("marshal schema payload: %w", err)
	}
	a := schemaartifact.Artifact{
		Kind:         schemaartifact.KindSchema,
		CanonicalURI: id,
		Payload:      schemaartifact.Descriptor{MediaType: schemaartifact.SchemaMediaType},
		PayloadBytes: payload,
	}
	if err := a.ValidatePayloadFormat(); err != nil {
		return fmt.Errorf("schema payload format: %w", err)
	}
	return nil
}

// SchemaArtifactContextValidator implements ContextValidator with the
// schema-artifacts package. It delegates the JSON-LD context format check to
// artifact.ValidatePayloadFormat, which expands the @context offline.
type SchemaArtifactContextValidator struct{}

// ValidateContext asserts doc carries an @context and validates its JSON-LD
// format offline via the schema-artifacts package.
func (SchemaArtifactContextValidator) ValidateContext(doc any) error {
	m, ok := doc.(map[string]any)
	if !ok {
		return fmt.Errorf("context is not a JSON object")
	}
	if _, ok := m["@context"]; !ok {
		return fmt.Errorf("context is missing @context")
	}

	payload, err := json.Marshal(doc)
	if err != nil {
		return fmt.Errorf("marshal context payload: %w", err)
	}
	a := schemaartifact.Artifact{
		Kind: schemaartifact.KindContext,
		// CanonicalURI is intentionally empty: ValidatePayloadFormat's context
		// branch expands the @context and never reads CanonicalURI (unlike the
		// schema branch, which uses it as the compiler resource location). A
		// context artifact has no $id to supply one.
		Payload:      schemaartifact.Descriptor{MediaType: schemaartifact.ContextMediaType},
		PayloadBytes: payload,
	}
	if err := a.ValidatePayloadFormat(); err != nil {
		return fmt.Errorf("context payload format: %w", err)
	}
	return nil
}
