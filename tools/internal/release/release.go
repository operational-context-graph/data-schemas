// Package release assembles the authoring-side release input the Schema Release
// Importer consumes: the set of artifacts with their content digests,
// dependencies, and release source.
//
// This is the PROVIDER's output. It carries only values derivable from the
// repository. The Schema Registry mints the registry-owned fields at import
// (opaque artifactRevision, canonicalUri, createdUnderSchemaVersion). We do not
// invent those. The release input lets the importer, and the schema-artifacts package's
// schema-artifacts package, validate payloads and digests before publication.
package release

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"

	"github.com/operational-context-graph/data-schemas/tools/pkg/artifact"
)

// Media types from the v0.1.0 specs.
const (
	MediaTypeSchema        = "application/schema+json"
	MediaTypeContext       = "application/ld+json;profile=\"http://www.w3.org/ns/json-ld#context\""
	MediaTypeDescriptor    = "application/vnd.apeiro.ocg.source-mapping.v1+json"
	MediaTypeProgramJSON   = "application/vnd.apeiro.ocg.source-mapping-program.v1+json"
	MediaTypeProgramOcgdsl = "application/vnd.apeiro.ocg.source-mapping-program.v1+ocgdsl"
	// MediaTypeManifest is the OCM resource media type for the JCS-serialized
	// Schema Release Manifest embedded via File/v1.
	MediaTypeManifest   = "application/vnd.apeiro.ocg.schema-release-manifest.v1+json"
	ResourceRoleProgram = "program"
	formatVersion       = "0.1.0"
)

var semverRe = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

// Byte is a content byte descriptor for a payload or resource.
type Byte struct {
	MediaType  string `json:"mediaType"`
	Digest     string `json:"digest"`
	Size       int64  `json:"size"`
	BundlePath string `json:"bundlePath"`
}

// Resource is an additional byte resource owned by an artifact (e.g. a program).
type Resource struct {
	Name string `json:"name"`
	Role string `json:"role"`
	Byte
}

// Dependency references another artifact by logical identity. The provider does
// not know revisions, so it omits them; the registry completes them at import.
type Dependency struct {
	Kind         string `json:"kind"`
	ArtifactType string `json:"artifactType"`
}

// Artifact is one release-input artifact entry (provider-owned fields only).
type Artifact struct {
	Kind         string       `json:"kind"`
	ArtifactType string       `json:"artifactType"`
	SchemaClass  string       `json:"schemaClass,omitempty"`
	Stores       []string     `json:"stores,omitempty"`
	Payload      Byte         `json:"payload"`
	Resources    []Resource   `json:"resources"`
	Dependencies []Dependency `json:"dependencies"`
}

// Source identifies the Git snapshot the release was published from.
type Source struct {
	Repository string `json:"repository"`
	Commit     string `json:"commit"`
}

// Input is the authoring-side release input document.
type Input struct {
	FormatVersion string     `json:"formatVersion"`
	SchemaVersion string     `json:"schemaVersion"`
	Source        Source     `json:"source"`
	Artifacts     []Artifact `json:"artifacts"`
}

// Build assembles the release input for every artifact under root.
func Build(root, schemaVersion string, src Source) (Input, error) {
	if !semverRe.MatchString(schemaVersion) {
		return Input{}, fmt.Errorf("schemaVersion %q is not MAJOR.MINOR.PATCH", schemaVersion)
	}
	if src.Repository == "" || src.Commit == "" {
		return Input{}, fmt.Errorf("source repository and commit are required")
	}

	arts, err := artifact.Discover(root)
	if err != nil {
		return Input{}, fmt.Errorf("discover artifacts: %w", err)
	}

	var entries []Artifact
	seen := map[string]string{} // kind/artifactType -> artifact dir, for duplicate detection
	for _, a := range arts {
		entry, err := buildEntry(a, root)
		if err != nil {
			return Input{}, err
		}
		// A logical identity (kind, artifactType) must select exactly one
		// artifact. Two artifacts with the same identity would collide silently
		// in the manifest's revision index, canonicalUri, and uriCatalog.
		key := entry.Kind + "/" + entry.ArtifactType
		if prev, dup := seen[key]; dup {
			return Input{}, fmt.Errorf("duplicate artifact identity %s: %s and %s", key, prev, a.Dir)
		}
		seen[key] = a.Dir
		entries = append(entries, entry)
	}

	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Kind != entries[j].Kind {
			return entries[i].Kind < entries[j].Kind
		}
		return entries[i].ArtifactType < entries[j].ArtifactType
	})

	return Input{
		FormatVersion: formatVersion,
		SchemaVersion: schemaVersion,
		Source:        src,
		Artifacts:     entries,
	}, nil
}

// Marshal serializes the input to deterministic JSON (sorted keys, trailing
// newline trimmed), matching the converter's determinism.
func (in Input) Marshal() ([]byte, error) {
	b, err := json.MarshalIndent(in, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal release input: %w", err)
	}
	return b, nil
}
