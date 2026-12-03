package release

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	schemaartifact "github.com/operational-context-graph/operational-context-graph/services/schema-registry/pkg/schema-artifacts/artifact"
	sourcemapping "github.com/operational-context-graph/operational-context-graph/services/schema-registry/pkg/schema-artifacts/source-mapping"

	"github.com/operational-context-graph/data-schemas/tools/pkg/artifact"
	"github.com/operational-context-graph/data-schemas/tools/pkg/convert"
	"github.com/operational-context-graph/data-schemas/tools/pkg/digest"
)

// ValidateDescriptors runs the schema-artifacts source-mapping validator against
// every source mapping in the built manifest. It runs at release time, after the
// ledger has bound an exact revision to every artifact, so each schema reference
// can carry the revision selector the schema-artifacts parser requires. Authored
// descriptors carry id only; this binds the selector from the manifest's
// resolved revisions before calling the parser.
//
// It verifies descriptor structure, format version, program byte integrity and
// bindings, and resolves every schema reference against the release's selected
// revisions. root locates the descriptor and program bytes on disk.
func ValidateDescriptors(m Manifest, root string) error {
	revByType := map[string]string{}   // artifactType -> revision (schema kind)
	classByType := map[string]string{} // artifactType -> schemaClass (schema kind)
	for _, a := range m.Artifacts {
		if a.Kind == string(artifact.KindSchema) {
			revByType[a.ArtifactType] = a.ArtifactRevision
			classByType[a.ArtifactType] = a.SchemaClass
		}
	}

	lineage := buildLineage(m, revByType, classByType)

	for _, a := range m.Artifacts {
		if a.Kind != string(artifact.KindSourceMapping) {
			continue
		}
		if err := validateOneDescriptor(a, root, revByType, classByType, lineage); err != nil {
			return fmt.Errorf("source-mapping %s: %w", a.ArtifactType, err)
		}
	}
	return nil
}

// buildLineage builds the single-release lineage the validator resolves schema
// references against: every schema in this release with its bound revision and
// class.
func buildLineage(m Manifest, revByType, classByType map[string]string) []sourcemapping.Release {
	schemas := make([]sourcemapping.Schema, 0, len(revByType))
	for typ, rev := range revByType {
		schemas = append(schemas, sourcemapping.Schema{
			Type:     typ,
			Revision: rev,
			Class:    schemaartifact.SchemaClass(classByType[typ]),
		})
	}
	return []sourcemapping.Release{{Version: m.SchemaVersion, Schemas: schemas}}
}

func validateOneDescriptor(a ManifestArtifact, root string, revByType, classByType map[string]string, lineage []sourcemapping.Release) error {
	dir, err := mappingDir(root, a.ArtifactType)
	if err != nil {
		return err
	}

	// Bind the ledger revision onto every schema reference, producing the
	// released descriptor form the schema-artifacts parser accepts.
	bound, err := boundDescriptorBytes(filepath.Join(dir, "descriptor.yaml"), revByType)
	if err != nil {
		return err
	}

	resources, err := programResources(dir, a.Resources)
	if err != nil {
		return err
	}

	// The descriptor bytes handed to the parser are the selector-bound form, so
	// the payload descriptor must describe those exact bytes, not the authored
	// id-only bytes recorded in the manifest.
	art := schemaartifact.Artifact{
		Kind:         schemaartifact.KindSourceMapping,
		Type:         a.ArtifactType,
		Revision:     a.ArtifactRevision,
		TargetSchema: a.TargetSchemaVersion, // the targeted canonical release version
		Payload: schemaartifact.Descriptor{
			MediaType:  a.Payload.MediaType,
			Digest:     digest.Bytes(bound),
			Size:       int64(len(bound)),
			BundlePath: a.Payload.BundlePath,
		},
		PayloadBytes: bound,
		Resources:    resources,
		Dependencies: mappingArtifactDeps(a.Dependencies),
	}

	ctx := sourcemapping.ValidationContext{
		Version: a.TargetSchemaVersion,
		Lineage: lineage,
	}
	if _, err := sourcemapping.Validate(art, ctx); err != nil {
		return err
	}
	return nil
}

// boundDescriptorBytes reads the authored descriptor, converts it to JSON, and
// injects the resolved revision selector into sourceSchema and every
// transformation targetSchema. The authored form carries id only; the released
// form carries id plus the exact revision.
func boundDescriptorBytes(descriptorYAML string, revByType map[string]string) ([]byte, error) {
	jsonBytes, err := convert.File(descriptorYAML)
	if err != nil {
		return nil, err
	}
	var doc map[string]any
	if err = json.Unmarshal(jsonBytes, &doc); err != nil {
		return nil, fmt.Errorf("parse descriptor %s: %w", descriptorYAML, err)
	}

	if err = bindReference(doc, "sourceSchema", revByType); err != nil {
		return nil, err
	}
	programs, _ := doc["programs"].(map[string]any)
	if programs != nil {
		if transformations, ok := programs["transformations"].([]any); ok {
			for i, raw := range transformations {
				t, ok := raw.(map[string]any)
				if !ok {
					return nil, fmt.Errorf("transformations[%d] is not an object", i)
				}
				if err = bindReference(t, "targetSchema", revByType); err != nil {
					return nil, err
				}
			}
		}
	}

	out, err := json.Marshal(doc)
	if err != nil {
		return nil, fmt.Errorf("marshal bound descriptor: %w", err)
	}
	return out, nil
}

// bindReference sets ref.revision from revByType, keyed on ref.id.
func bindReference(parent map[string]any, field string, revByType map[string]string) error {
	ref, ok := parent[field].(map[string]any)
	if !ok {
		return fmt.Errorf("%s is not an object", field)
	}
	id, ok := ref["id"].(string)
	if !ok || id == "" {
		return fmt.Errorf("%s.id is missing", field)
	}
	rev, ok := revByType[id]
	if !ok {
		return fmt.Errorf("%s.id %q does not resolve to a schema revision in this release", field, id)
	}
	ref["revision"] = rev
	return nil
}

// programResources reads each program file and builds a schema-artifacts resource
// with its exact bytes. The manifest resource names the program by its on-disk
// filename (the authoring rule), so the file sits beside the descriptor.
func programResources(dir string, resources []Resource) ([]schemaartifact.Resource, error) {
	out := make([]schemaartifact.Resource, 0, len(resources))
	for _, r := range resources {
		if err := CheckProgramRef(r.Name); err != nil {
			return nil, err
		}
		path := filepath.Join(dir, r.Name)
		b, err := os.ReadFile(path) //nolint:gosec // r.Name is validated by CheckProgramRef to be a clean relative path inside the mapping dir
		if err != nil {
			return nil, fmt.Errorf("read program %s: %w", path, err)
		}
		out = append(out, schemaartifact.Resource{
			Name: r.Name,
			Role: schemaartifact.ResourceRoleProgram,
			Descriptor: schemaartifact.Descriptor{
				MediaType:  r.MediaType,
				Digest:     r.Digest,
				Size:       r.Size,
				BundlePath: r.BundlePath,
			},
			Bytes: b,
		})
	}
	return out, nil
}

// mappingArtifactDeps maps release dependencies to schema-artifacts dependencies.
func mappingArtifactDeps(deps []ManifestDependency) []schemaartifact.Dependency {
	out := make([]schemaartifact.Dependency, 0, len(deps))
	for _, d := range deps {
		out = append(out, schemaartifact.Dependency{
			Kind:     schemaartifact.Kind(d.Kind),
			Type:     d.ArtifactType,
			Revision: d.ArtifactRevision,
		})
	}
	return out
}

// mappingDir finds the directory of the source mapping with the given artifact
// type (its descriptor id). It discovers artifacts and matches on the descriptor
// id, since folder names are human organization, not identity.
func mappingDir(root, artifactType string) (string, error) {
	arts, err := artifact.Discover(root)
	if err != nil {
		return "", err
	}
	for _, a := range arts {
		if a.Kind != artifact.KindSourceMapping {
			continue
		}
		d, err := parseDescriptor(a.DescriptorFile)
		if err != nil {
			return "", err
		}
		if d.ID == artifactType {
			return a.Dir, nil
		}
	}
	return "", fmt.Errorf("no source mapping with id %q under %s", artifactType, root)
}
