package release

import (
	"encoding/json"
	"fmt"

	schemaartifact "github.com/operational-context-graph/operational-context-graph/services/schema-registry/pkg/schema-artifacts/artifact"
	manifestpkg "github.com/operational-context-graph/operational-context-graph/services/schema-registry/pkg/schema-artifacts/manifest"
	sourcemapping "github.com/operational-context-graph/operational-context-graph/services/schema-registry/pkg/schema-artifacts/source-mapping"
)

// BindSelectors injects the release-resolved revision selector and each
// program's computed digest into a source mapping descriptor. The authored
// descriptor carries schema ids only and no program digest; the released
// descriptor carries each id plus the exact revision the parser requires, and
// each program binding plus the SHA-256 of its program bytes.
//
// authoredJSON is the authored descriptor already converted to JSON. revByType
// maps a schema artifactType (the ref id) to its resolved revision in this
// release. programDigests maps a programRef to the `sha-256:<hex>` digest of
// that program's exact bytes, computed by the caller from the shipped bytes, so
// the injected programDigest equals the program resource digest by
// construction. The returned bytes are the bound descriptor the manifest records
// as the source mapping payload and the bundle ships as release content.
func BindSelectors(authoredJSON []byte, revByType, programDigests map[string]string) ([]byte, error) {
	var doc map[string]any
	if err := json.Unmarshal(authoredJSON, &doc); err != nil {
		return nil, fmt.Errorf("parse descriptor: %w", err)
	}

	if err := bindReference(doc, "sourceSchema", revByType); err != nil {
		return nil, err
	}
	if programs, ok := doc["programs"].(map[string]any); ok {
		if transformations, ok := programs["transformations"].([]any); ok {
			for i, raw := range transformations {
				t, ok := raw.(map[string]any)
				if !ok {
					return nil, fmt.Errorf("transformations[%d] is not an object", i)
				}
				if err := bindReference(t, "targetSchema", revByType); err != nil {
					return nil, err
				}
			}
		}
	}
	if err := bindProgramDigests(doc, programDigests); err != nil {
		return nil, err
	}

	out, err := json.Marshal(doc)
	if err != nil {
		return nil, fmt.Errorf("marshal bound descriptor: %w", err)
	}
	return out, nil
}

// bindProgramDigests sets programDigest on the condition and every
// transformation program reference in a decoded descriptor document, keyed on
// each reference's programRef. It is shared by the bundle's bound descriptor
// (BindSelectors) and the release payload digest (descriptorJSONWith), so both
// agree on which program bytes a mapping commits to. A programRef with no
// computed digest is an error: the descriptor and the computed set must agree.
func bindProgramDigests(doc map[string]any, programDigests map[string]string) error {
	programs, ok := doc["programs"].(map[string]any)
	if !ok {
		return nil
	}
	if condition, ok := programs["condition"].(map[string]any); ok {
		if err := bindProgramDigest(condition, programDigests); err != nil {
			return fmt.Errorf("condition: %w", err)
		}
	}
	if transformations, ok := programs["transformations"].([]any); ok {
		for i, raw := range transformations {
			t, ok := raw.(map[string]any)
			if !ok {
				return fmt.Errorf("transformations[%d] is not an object", i)
			}
			if err := bindProgramDigest(t, programDigests); err != nil {
				return fmt.Errorf("transformations[%d]: %w", i, err)
			}
		}
	}
	return nil
}

// bindProgramDigest sets a program binding's programDigest from programDigests,
// keyed on the binding's programRef. The digest is derived from the shipped
// program bytes, so the authored descriptor omits it.
func bindProgramDigest(binding map[string]any, programDigests map[string]string) error {
	ref, ok := binding["programRef"].(string)
	if !ok || ref == "" {
		return fmt.Errorf("programRef is missing")
	}
	dig, ok := programDigests[ref]
	if !ok {
		return fmt.Errorf("programRef %q has no computed digest", ref)
	}
	binding["programDigest"] = dig
	return nil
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

// SchemaRevisions returns the schema artifactType -> revision map for a built
// manifest. It is the selector source BindSelectors resolves against: only
// schema-kind artifacts own the revisions a source mapping references.
func SchemaRevisions(m Manifest) map[string]string {
	revByType := map[string]string{}
	for _, a := range m.Artifacts {
		if a.Kind == string(schemaartifact.KindSchema) {
			revByType[a.ArtifactType] = a.ArtifactRevision
		}
	}
	return revByType
}

// Validate runs the schema-artifacts validators over a built manifest and its
// derived bytes. content supplies the exact bytes for every payload and resource
// bundlePath, so validation matches the manifest descriptors by construction.
//
// Every release validates:
//   - each artifact through artifact.Artifact.Validate(origin): identity,
//     canonicalUri path shape, and payload and resource byte integrity;
//   - every source mapping through sourcemapping.ValidateRelease against the
//     release's selected schemas: descriptor shape, program bindings, and schema
//     reference resolution;
//   - the manifest's own structure through manifest.Parse: format declarations,
//     the source block, unique bundle paths, and the catalog shapes.
//
// manifest.Validate is not called. Its reference-closure and lineage checks need
// trusted predecessor history, which this repository, as the producer, never
// retains. The Schema Registry importer holds the published history and validates
// lineage across releases. Running the same checks for every release keeps the
// validation consistent and avoids an initial-release special case.
func Validate(m Manifest, origin string, content map[string][]byte) error {
	arts, err := validationArtifacts(m, content)
	if err != nil {
		return err
	}

	for key, art := range arts {
		if vErr := art.Validate(origin); vErr != nil {
			return fmt.Errorf("artifact %s/%s: %w", key.Kind, key.Type, vErr)
		}
	}

	if mErr := validateSourceMappings(m, arts); mErr != nil {
		return mErr
	}

	jcs, err := m.JCS()
	if err != nil {
		return err
	}
	if _, pErr := manifestpkg.Parse(jcs); pErr != nil {
		return fmt.Errorf("manifest structure: %w", pErr)
	}
	return nil
}

// validateSourceMappings resolves every source mapping against the release's
// selected schemas. The lineage is the single containing release, which suffices
// because every mapping targets this release's schema version.
func validateSourceMappings(m Manifest, arts map[schemaartifact.Dependency]schemaartifact.Artifact) error {
	schemas := make([]sourcemapping.Schema, 0)
	for _, a := range m.Artifacts {
		if a.Kind == string(schemaartifact.KindSchema) {
			schemas = append(schemas, sourcemapping.Schema{
				Type:     a.ArtifactType,
				Revision: a.ArtifactRevision,
				Class:    schemaartifact.SchemaClass(a.SchemaClass),
			})
		}
	}
	lineage := []sourcemapping.Release{{Version: m.SchemaVersion, Schemas: schemas}}

	mappings := make([]schemaartifact.Artifact, 0)
	for _, a := range m.Artifacts {
		if a.Kind != string(schemaartifact.KindSourceMapping) {
			continue
		}
		key := schemaartifact.Dependency{
			Kind:     schemaartifact.KindSourceMapping,
			Type:     a.ArtifactType,
			Revision: a.ArtifactRevision,
		}
		mappings = append(mappings, arts[key])
	}

	if _, err := sourcemapping.ValidateRelease(mappings, sourcemapping.ValidationContext{
		Version: m.SchemaVersion,
		Lineage: lineage,
	}); err != nil {
		return fmt.Errorf("source mapping agreement: %w", err)
	}
	return nil
}

// validationArtifacts builds the schema-artifacts Artifact for every manifest
// entry, keyed by immutable identity, with exact payload and resource bytes from
// content. The metadata is copied from the manifest so it matches the recorded
// selection, and manifest.Validate re-parses the JCS bytes against these.
func validationArtifacts(m Manifest, content map[string][]byte) (map[schemaartifact.Dependency]schemaartifact.Artifact, error) {
	artifacts := make(map[schemaartifact.Dependency]schemaartifact.Artifact, len(m.Artifacts))
	for _, a := range m.Artifacts {
		art, err := validationArtifact(a, content)
		if err != nil {
			return nil, err
		}
		key := schemaartifact.Dependency{
			Kind:     schemaartifact.Kind(a.Kind),
			Type:     a.ArtifactType,
			Revision: a.ArtifactRevision,
		}
		artifacts[key] = art
	}
	return artifacts, nil
}

// validationArtifact builds one schema-artifacts Artifact from a manifest entry
// and the derived content bytes. The metadata must deep-equal the manifest
// selection (manifest.Validate matchesSelection), so every field is copied from
// the manifest entry, and the exact payload and resource bytes come from content.
func validationArtifact(a ManifestArtifact, content map[string][]byte) (schemaartifact.Artifact, error) {
	payloadBytes, ok := content[a.Payload.BundlePath]
	if !ok {
		return schemaartifact.Artifact{}, fmt.Errorf("no content for payload bundlePath %q", a.Payload.BundlePath)
	}

	resources := make([]schemaartifact.Resource, 0, len(a.Resources))
	for _, r := range a.Resources {
		b, ok := content[r.BundlePath]
		if !ok {
			return schemaartifact.Artifact{}, fmt.Errorf("no content for resource bundlePath %q", r.BundlePath)
		}
		resources = append(resources, schemaartifact.Resource{
			Name: r.Name,
			Role: schemaartifact.ResourceRole(r.Role),
			Descriptor: schemaartifact.Descriptor{
				MediaType:  r.MediaType,
				Digest:     r.Digest,
				Size:       r.Size,
				BundlePath: r.BundlePath,
			},
			Bytes: b,
		})
	}

	deps := make([]schemaartifact.Dependency, 0, len(a.Dependencies))
	for _, d := range a.Dependencies {
		deps = append(deps, schemaartifact.Dependency{
			Kind:     schemaartifact.Kind(d.Kind),
			Type:     d.ArtifactType,
			Revision: d.ArtifactRevision,
		})
	}

	return schemaartifact.Artifact{
		Kind:                      schemaartifact.Kind(a.Kind),
		Type:                      a.ArtifactType,
		Revision:                  a.ArtifactRevision,
		CreatedUnderSchemaVersion: a.CreatedUnderSchemaVersion,
		SchemaClass:               schemaartifact.SchemaClass(a.SchemaClass),
		TargetSchema:              a.TargetSchemaVersion,
		CanonicalURI:              a.CanonicalURI,
		Payload: schemaartifact.Descriptor{
			MediaType:  a.Payload.MediaType,
			Digest:     a.Payload.Digest,
			Size:       a.Payload.Size,
			BundlePath: a.Payload.BundlePath,
		},
		PayloadBytes: payloadBytes,
		Resources:    resources,
		Dependencies: deps,
	}, nil
}
