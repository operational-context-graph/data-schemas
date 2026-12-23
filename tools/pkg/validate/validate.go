package validate

import (
	"encoding/json"
	"fmt"

	"github.com/operational-context-graph/data-schemas/tools/pkg/artifact"
	"github.com/operational-context-graph/data-schemas/tools/pkg/convert"
)

// Validators groups the payload format validators. The fields are interfaces so
// the schema-artifacts package backs the implementations.
type Validators struct {
	Schema  SchemaValidator
	Context ContextValidator
}

// Default returns the payload validators backed by the schema-artifacts package.
//
// Source-mapping descriptors are not validated at authoring time: the
// schema-artifacts source-mapping validator requires the revision selectors a
// release binds, which do not exist at authoring time. Descriptor conformance is
// validated at release time (see internal/release.Validate).
func Default() Validators {
	return Validators{
		Schema:  SchemaArtifactSchemaValidator{},
		Context: SchemaArtifactContextValidator{},
	}
}

// Tree validates every artifact discovered under root. It returns every
// validation error found, so one bad artifact does not hide others.
func Tree(root string) []error {
	arts, err := artifact.Discover(root)
	if err != nil {
		return []error{fmt.Errorf("discover artifacts: %w", err)}
	}
	v := Default()
	schemaIDs := schemaIDSet(arts)

	var errs []error
	errs = append(errs, duplicateSchemaErrors(arts)...)
	for _, a := range arts {
		if err := validateOne(v, a, schemaIDs); err != nil {
			errs = append(errs, err)
		}
	}
	return errs
}

// duplicateSchemaErrors reports schemas that collide on identity: two schemas
// with the same $id, or two schemas deriving the same artifactType. Resolution
// of source/target references keys on artifactType, so a duplicate type would
// let one schema silently stand in for another.
func duplicateSchemaErrors(arts []artifact.Artifact) []error {
	var errs []error
	ids := map[string]string{}   // $id -> first dir
	types := map[string]string{} // artifactType -> first dir
	for _, a := range arts {
		if a.Kind != artifact.KindSchema {
			continue
		}
		if first, dup := ids[a.Meta.ID]; dup {
			errs = append(errs, fmt.Errorf("%s: duplicate schema $id %q (also in %s)", a.Dir, a.Meta.ID, first))
		} else {
			ids[a.Meta.ID] = a.Dir
		}
		if first, dup := types[a.Meta.ArtifactType]; dup {
			errs = append(errs, fmt.Errorf("%s: duplicate artifactType %q (also in %s)", a.Dir, a.Meta.ArtifactType, first))
		} else {
			types[a.Meta.ArtifactType] = a.Dir
		}
	}
	return errs
}

// schemaIDSet collects every schema's $id, so a context's x-describes can resolve
// to a known schema.
func schemaIDSet(arts []artifact.Artifact) map[string]bool {
	ids := map[string]bool{}
	for _, a := range arts {
		if a.Kind == artifact.KindSchema {
			ids[a.Meta.ID] = true
		}
	}
	return ids
}

func validateOne(v Validators, a artifact.Artifact, schemaIDs map[string]bool) error {
	switch a.Kind {
	case artifact.KindSchema:
		// TODO(iri-pattern): add a JSON Schema `pattern` to the `iri` field on the
		// canonical entity schemas so this path rejects a malformed iri. Deferred .
		doc, err := convertToAny(a.PayloadFile)
		if err != nil {
			return err
		}
		if err := v.Schema.ValidateSchema(doc); err != nil {
			return fmt.Errorf("%s: %w", a.PayloadFile, err)
		}
	case artifact.KindContext:
		doc, err := convertToAny(a.PayloadFile)
		if err != nil {
			return err
		}
		if err := v.Context.ValidateContext(doc); err != nil {
			return fmt.Errorf("%s: %w", a.PayloadFile, err)
		}
		if !schemaIDs[a.Meta.Describes] {
			return fmt.Errorf("%s: %s %q does not resolve to a known schema", a.PayloadFile, artifact.DescribesKey, a.Meta.Describes)
		}
	case artifact.KindSourceMapping:
		// Not validated at authoring time; see Default.
		//
		// Two distinct validations are pending here, with different blockers:
		//
		// TODO(authoring-sourcemapping): validate the descriptor's revision-free
		// structure here (shape, engine metadata, program bindings, schema
		// reference existence/class). Blocked: sourcemapping.ValidateRelease
		// rejects an id-only reference because it requires the revision selectors a
		// release binds, which do not exist at authoring time. Needs a revision-free
		// structural entry point from schema-artifacts — see Request 1 in
		// docs/schema-artifacts-adoption-requests.md. Until then a source mapping is
		// first validated at release time (internal/release.Validate).
		//
		// TODO(sml-program-body): validate program bodies — a condition is valid
		// CEL, a transformation is valid SML, each is well-formed against the source
		// schema. This is separate from and later than the structural check above:
		// it is not unblocked by Request 1. No validator exists yet; the
		// schema-artifacts package checks program bytes only for digest integrity
		// and binding, never opening or compiling them. Pull this in when the Schema
		// Registry's SML package is available (plan: round-trip-bound-payload.md
		// "out of scope", PR #278).
		return nil
	default:
		return fmt.Errorf("%s: unknown kind %q", a.Dir, a.Kind)
	}
	return nil
}

// convertToAny converts an authored YAML payload to JSON and parses it into a
// generic value for the validators.
func convertToAny(path string) (any, error) {
	b, err := convert.File(path)
	if err != nil {
		return nil, err
	}
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return v, nil
}
