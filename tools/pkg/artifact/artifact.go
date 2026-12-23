// Package artifact discovers artifacts in the tree and derives their identity.
//
// Identity is not stored in a sidecar file and does not depend on folder names:
//
//   - kind comes from the payload filename (schema.yaml, context.yaml,
//     descriptor.yaml).
//   - a schema's artifactType comes from the path segment of its $id; a schema's
//     schemaClass is the authored x-schema-class keyword in the payload.
//   - a context has no $id, so its artifactType comes from its directory name —
//     the single, documented exception, because a JSON-LD context carries no
//     self-identity and must stay a standard document.
package artifact

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"

	"github.com/operational-context-graph/data-schemas/tools/pkg/convert"

	schemaartifact "github.com/operational-context-graph/operational-context-graph/services/schema-registry/pkg/schema-artifacts/artifact"
)

// Kind is the artifact kind. It aliases the schema-artifacts Kind, so the two
// packages name one type and these constants have a single definition.
type Kind = schemaartifact.Kind

const (
	KindSchema        = schemaartifact.KindSchema
	KindContext       = schemaartifact.KindContext
	KindSourceMapping = schemaartifact.KindSourceMapping
)

// SchemaClassKey is the authored extension keyword that carries a schema's
// class. JSON Schema validators ignore unknown keywords, so the payload stays
// valid.
const SchemaClassKey = "x-schema-class"

// DescribesKey is the authored extension keyword on a context that names, by
// $id, the schema the context annotates. It sits beside @context; JSON-LD
// ignores it.
const DescribesKey = "x-describes"

// StoreKey is the authored extension keyword on a canonical schema that lists
// the OCG stores accepting its canonical records. Required on a canonical
// schema; forbidden on a source-record schema.
const StoreKey = "x-store"

// IDBase is the expected base URL for every schema and meta-schema $id. It is a
// stable, literal identifier prefix, not a fetched URL (validation is offline).
// It is the single authoritative definition of the publication base; external
// importers of this package read it here, and no other file declares its own.
// The host is the OCG publication domain. Changing it is a deliberate identity
// change: re-stamp every $id and bump versions.
const IDBase = "https://operational-context-graph.dev/"

// validClasses is the set of x-schema-class values this repository authors:
// entity-type, edge-type, source-record. The values come from the
// schema-artifacts SchemaClass constants, so they validate there without
// change. identifier-type is a schema-artifacts class this repository does not
// author.
var validClasses = map[string]bool{
	string(schemaartifact.SchemaClassEntity): true,
	string(schemaartifact.SchemaClassEdge):   true,
	string(schemaartifact.SchemaClassSource): true,
}

// validStores is the fixed set of OCG store identifiers (manifest spec v0.1.0).
var validStores = map[string]bool{
	"data-center-inventory":       true,
	"telemetry-store":             true,
	"insights-repository":         true,
	"recorded-actions-repository": true,
}

// ValidClass reports whether c is an allowed x-schema-class value.
func ValidClass(c string) bool {
	return validClasses[c]
}

// IsCanonicalClass reports whether a schema class governs canonical records
// (and therefore requires a store placement). source-record does not.
func IsCanonicalClass(c string) bool {
	return c == string(schemaartifact.SchemaClassEntity) || c == string(schemaartifact.SchemaClassEdge)
}

// Meta is the derived identity of an artifact.
type Meta struct {
	Kind         Kind
	ArtifactType string
	SchemaClass  string   // schema kind only; empty for context and source-mapping
	ID           string   // schema kind only: the schema's $id
	Describes    string   // context kind only: the $id of the schema it annotates
	Stores       []string // canonical schema only: x-store OCG store placements
}

// Artifact is one discovered artifact unit.
type Artifact struct {
	Kind           Kind
	Dir            string
	Meta           Meta
	PayloadFile    string // schema.yaml or context.yaml; empty for a source mapping
	DescriptorFile string // descriptor.yaml, set for a source mapping
}

// idSegment matches the type segment of a version-free $id, the last path
// element: https://.../schema/<type>. The $id carries no version; versioning
// lives at the release level (semver schemaVersion) and the per-artifact
// revision (content digest) in the release manifest.
var idSegment = regexp.MustCompile(`/schema/([a-z0-9]+(?:-[a-z0-9]+)*)/?$`)

// Discover walks root and returns every artifact unit, keyed off the payload
// file present in each directory.
func Discover(root string) ([]Artifact, error) {
	var found []Artifact
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		dir := filepath.Dir(path)
		switch d.Name() {
		case "schema.yaml":
			a, err := discoverSchema(dir, path)
			if err != nil {
				return err
			}
			found = append(found, a)
		case "context.yaml":
			a, err := discoverContext(dir, path)
			if err != nil {
				return err
			}
			found = append(found, a)
		case "descriptor.yaml":
			found = append(found, Artifact{
				Kind:           KindSourceMapping,
				Dir:            dir,
				DescriptorFile: path,
				Meta:           Meta{Kind: KindSourceMapping},
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return found, nil
}

// discoverSchema derives a schema's identity from its payload: artifactType from
// the $id, schemaClass from x-schema-class.
func discoverSchema(dir, payloadPath string) (Artifact, error) {
	doc, err := convertToMap(payloadPath)
	if err != nil {
		return Artifact{}, err
	}

	id, _ := doc["$id"].(string)
	if id == "" {
		return Artifact{}, fmt.Errorf("%s: schema is missing $id", payloadPath)
	}
	m := idSegment.FindStringSubmatch(id)
	if m == nil {
		return Artifact{}, fmt.Errorf("%s: cannot derive artifactType from $id %q", payloadPath, id)
	}
	artifactType := m[1]

	class, ok := doc[SchemaClassKey].(string)
	if !ok || class == "" {
		return Artifact{}, fmt.Errorf("%s: schema is missing %s", payloadPath, SchemaClassKey)
	}
	if !validClasses[class] {
		return Artifact{}, fmt.Errorf("%s: invalid %s %q", payloadPath, SchemaClassKey, class)
	}

	stores, err := readStores(doc, class, payloadPath)
	if err != nil {
		return Artifact{}, err
	}

	return Artifact{
		Kind:        KindSchema,
		Dir:         dir,
		PayloadFile: payloadPath,
		Meta: Meta{
			Kind:         KindSchema,
			ArtifactType: artifactType,
			SchemaClass:  class,
			ID:           id,
			Stores:       stores,
		},
	}, nil
}

// discoverContext derives a context's identity from x-describes: the $id of the
// schema it annotates. The context's artifactType is that schema's type. The
// validate layer confirms the target schema actually exists.
func discoverContext(dir, payloadPath string) (Artifact, error) {
	doc, err := convertToMap(payloadPath)
	if err != nil {
		return Artifact{}, err
	}

	describes, ok := doc[DescribesKey].(string)
	if !ok || describes == "" {
		return Artifact{}, fmt.Errorf("%s: context is missing %s", payloadPath, DescribesKey)
	}
	m := idSegment.FindStringSubmatch(describes)
	if m == nil {
		return Artifact{}, fmt.Errorf("%s: %s %q is not a schema $id", payloadPath, DescribesKey, describes)
	}

	return Artifact{
		Kind:        KindContext,
		Dir:         dir,
		PayloadFile: payloadPath,
		Meta: Meta{
			Kind:         KindContext,
			ArtifactType: m[1],
			Describes:    describes,
		},
	}, nil
}

// readStores reads and validates x-store. A canonical schema MUST declare a
// non-empty list of valid store ids. A source-record schema MUST NOT declare
// x-store at all (it describes input, not stored canonical data).
func readStores(doc map[string]any, class, payloadPath string) ([]string, error) {
	raw, present := doc[StoreKey]

	if !IsCanonicalClass(class) {
		if present {
			return nil, fmt.Errorf("%s: %s is forbidden on a %s schema", payloadPath, StoreKey, class)
		}
		return nil, nil
	}

	// Canonical class: required.
	if !present {
		return nil, fmt.Errorf("%s: canonical schema is missing %s", payloadPath, StoreKey)
	}
	list, ok := raw.([]any)
	if !ok || len(list) == 0 {
		return nil, fmt.Errorf("%s: %s must be a non-empty list of store ids", payloadPath, StoreKey)
	}
	stores := make([]string, 0, len(list))
	for _, v := range list {
		s, ok := v.(string)
		if !ok || !validStores[s] {
			return nil, fmt.Errorf("%s: invalid store id %v in %s", payloadPath, v, StoreKey)
		}
		stores = append(stores, s)
	}
	return stores, nil
}

// convertToMap converts a YAML payload to JSON and parses it into a map.
func convertToMap(path string) (map[string]any, error) {
	b, err := convert.File(path)
	if err != nil {
		return nil, err
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return m, nil
}
