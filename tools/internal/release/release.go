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
	"strconv"

	manifestpkg "github.com/operational-context-graph/operational-context-graph/services/schema-registry/pkg/schema-artifacts/manifest"

	"github.com/operational-context-graph/data-schemas/tools/pkg/artifact"
)

// Program media types approximate the Source Mapping Language (SML) v0.1.0 shape
// defined by the Schema Registry. The Registry owns the authoritative values.
// Defined once here so the version spelling lives in a single place.
//
// TODO(sml-media-types): the Schema Registry's SML specification owns these
// values, but its source-mapping Go package exports only DescriptorMediaType,
// not the program media types. Adopt the Registry's exported constants for the
// JSON transformation and CEL condition media types once that package provides
// them, and drop these literals.
const (
	// MediaTypeProgramSMLJSON labels a JSON transformation program.
	MediaTypeProgramSMLJSON = "application/vnd.apeiro.ocg.sml.v1+json"
	// MediaTypeProgramCEL labels a CEL text condition program.
	MediaTypeProgramCEL = "text/vnd.apeiro.ocg.cel.v1"
)

var semverRe = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

// compareSemver compares two MAJOR.MINOR.PATCH versions numerically. It returns
// -1 if a < b, 0 if equal, 1 if a > b, and an error if either is not a plain
// MAJOR.MINOR.PATCH string. Both inputs are already regex-shaped where this is
// called, so the error path guards against a malformed ledger rather than
// authored input.
func compareSemver(a, b string) (int, error) {
	am := semverRe.FindStringSubmatch(a)
	if am == nil {
		return 0, fmt.Errorf("version %q is not MAJOR.MINOR.PATCH", a)
	}
	bm := semverRe.FindStringSubmatch(b)
	if bm == nil {
		return 0, fmt.Errorf("version %q is not MAJOR.MINOR.PATCH", b)
	}
	for i := 1; i <= 3; i++ {
		// Submatches are digit runs with no leading zeros, so Atoi cannot fail.
		x, _ := strconv.Atoi(am[i])
		y, _ := strconv.Atoi(bm[i])
		if x != y {
			if x < y {
				return -1, nil
			}
			return 1, nil
		}
	}
	return 0, nil
}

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
	DocumentID   string       `json:"documentId,omitempty"` // schema kind only: the payload $id, cataloged alongside canonicalUri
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
		FormatVersion: string(manifestpkg.FormatVersion),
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
