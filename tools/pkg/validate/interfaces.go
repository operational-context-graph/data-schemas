// Package validate checks each artifact against its format rules.
//
// The three validator interfaces are the seam for the Schema Registry's
// schema-artifacts Go package:
//
//   - SchemaValidator    -> artifact.ValidatePayloadFormat (JSON Schema): adopted.
//   - ContextValidator   -> artifact.ValidatePayloadFormat (JSON-LD context): adopted.
//   - DescriptorValidator -> sourcemapping.Validate: our own Go at authoring time;
//     the schema-artifacts parser runs at release time, after selector binding.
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

// DescriptorValidator validates a source mapping directory.
type DescriptorValidator interface {
	// ValidateDescriptor validates the descriptor, its program digests, and
	// its ocg-dsl programs, and resolves its schema references against known.
	ValidateDescriptor(dir string, known KnownArtifacts) error
}

// KnownArtifacts is the set of artifact ids a descriptor may reference,
// grouped by what the reference must resolve to.
type KnownArtifacts struct {
	// SourceSchemas holds source-record schema ids (artifactType values).
	SourceSchemas map[string]bool
	// TargetSchemas holds canonical schema ids a transformation may target.
	TargetSchemas map[string]bool
	// SchemaIDs holds every schema's $id, for resolving a context's x-describes.
	SchemaIDs map[string]bool
}
