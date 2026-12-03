package validate

import (
	"encoding/json"
	"fmt"

	"github.com/operational-context-graph/data-schemas/tools/pkg/artifact"
	"github.com/operational-context-graph/data-schemas/tools/pkg/convert"
)

// Validators groups the three format validators. The fields are interfaces so
// the schema-artifacts package can replace the implementations later.
type Validators struct {
	Schema     SchemaValidator
	Context    ContextValidator
	Descriptor DescriptorValidator
}

// Default returns the payload validators backed by the schema-artifacts package
// and the descriptor validator backed by our own Go (release-time descriptor
// validation via schema-artifacts is applied separately, after selector binding).
func Default(meta MetaSchemas) Validators {
	return Validators{
		Schema:     SchemaArtifactSchemaValidator{},
		Context:    SchemaArtifactContextValidator{},
		Descriptor: DescriptorValidatorImpl{Meta: meta},
	}
}

// Tree validates every artifact discovered under root. It returns every
// validation error found, so one bad artifact does not hide others.
func Tree(root, schemasDir string) []error {
	arts, err := artifact.Discover(root)
	if err != nil {
		return []error{fmt.Errorf("discover artifacts: %w", err)}
	}
	meta, err := LoadMetaSchemas(schemasDir)
	if err != nil {
		return []error{err}
	}
	v := Default(meta)
	known := buildKnown(arts)

	var errs []error
	errs = append(errs, duplicateSchemaErrors(arts)...)
	for _, a := range arts {
		if err := validateOne(v, a, known); err != nil {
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

// buildKnown collects the artifact ids a descriptor may reference. A
// source-record schema is a valid sourceSchema. An entity-type or edge-type
// schema is a valid transformation target. Any other schemaClass is neither, so
// it is rejected explicitly rather than silently accepted.
func buildKnown(arts []artifact.Artifact) KnownArtifacts {
	known := KnownArtifacts{
		SourceSchemas: map[string]bool{},
		TargetSchemas: map[string]bool{},
		SchemaIDs:     map[string]bool{},
	}
	for _, a := range arts {
		if a.Kind != artifact.KindSchema {
			continue
		}
		known.SchemaIDs[a.Meta.ID] = true
		switch a.Meta.SchemaClass {
		case "source-record":
			known.SourceSchemas[a.Meta.ArtifactType] = true
		case "entity-type", "edge-type":
			known.TargetSchemas[a.Meta.ArtifactType] = true
		}
	}
	return known
}

func validateOne(v Validators, a artifact.Artifact, known KnownArtifacts) error {
	switch a.Kind {
	case artifact.KindSchema:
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
		if !known.SchemaIDs[a.Meta.Describes] {
			return fmt.Errorf("%s: %s %q does not resolve to a known schema", a.PayloadFile, artifact.DescribesKey, a.Meta.Describes)
		}
	case artifact.KindSourceMapping:
		if err := v.Descriptor.ValidateDescriptor(a.Dir, known); err != nil {
			return err
		}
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
