// Package validate checks each artifact against its format rules.
//
// The payload validators are the seam for the Schema Registry's schema-artifacts
// Go package:
//
//   - SchemaValidator  -> artifact.ValidatePayloadFormat (JSON Schema): adopted.
//   - ContextValidator -> artifact.ValidatePayloadFormat (JSON-LD context): adopted.
//
// Source-mapping descriptors are validated at release time (internal/release.Validate)
// through the schema-artifacts source-mapping validator, which requires the revision
// selectors a release binds. Authoring time has no revisions, so it does not validate
// descriptors.
//
// All checks run offline. No validator fetches a remote schema or context.
package validate

// SchemaValidator validates a converted JSON Schema document.
type SchemaValidator interface {
	// ValidateSchema reports whether doc is a valid JSON Schema (Draft
	// 2020-12) with a resolvable $id and references.
	ValidateSchema(doc any) error
}

// ContextValidator validates a converted JSON-LD context document.
type ContextValidator interface {
	// ValidateContext reports whether doc is a valid JSON-LD context.
	ValidateContext(doc any) error
}
