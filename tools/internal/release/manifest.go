package release

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/gowebpki/jcs"

	manifestpkg "github.com/operational-context-graph/operational-context-graph/services/schema-registry/pkg/schema-artifacts/manifest"
)

// Manifest is the full v0.1.0 Schema Release Manifest the publisher assembles
// and embeds (JCS-serialized) in the OCM CTF bundle. It conforms to the Schema
// Release Manifest Specification v0.1.0 defined by the Schema Registry.
//
// The authoring environment is the publisher: it fills every field, including
// artifactRevision, which is an opaque ULID carried by the revision ledger. The
// manifest is a build artifact, never committed.
type Manifest struct {
	Schema                string              `json:"$schema"`
	FormatVersion         string              `json:"formatVersion"`
	SchemaVersion         string              `json:"schemaVersion"`
	PreviousRelease       *PreviousRelease    `json:"previousRelease"`
	Source                Source              `json:"source"`
	Artifacts             []ManifestArtifact  `json:"artifacts"`
	SchemaContextBindings []SchemaContextBind `json:"schemaContextBindings"`
	URICatalog            []URICatalogEntry   `json:"uriCatalog"`
	StorageCatalog        []StorageEntry      `json:"storageCatalog"`
	Changes               *Changes            `json:"changes,omitempty"`
}

// PreviousRelease binds the release-history chain. Null for the first release.
type PreviousRelease struct {
	SchemaVersion  string `json:"schemaVersion"`
	ManifestDigest string `json:"manifestDigest"`
}

// ManifestArtifact is a full manifest artifact entry.
type ManifestArtifact struct {
	Kind                      string               `json:"kind"`
	ArtifactType              string               `json:"artifactType"`
	ArtifactRevision          string               `json:"artifactRevision"`
	CreatedUnderSchemaVersion string               `json:"createdUnderSchemaVersion"`
	SchemaClass               string               `json:"schemaClass,omitempty"`
	TargetSchemaVersion       string               `json:"targetSchemaVersion,omitempty"`
	CanonicalURI              string               `json:"canonicalUri"`
	Payload                   Byte                 `json:"payload"`
	Resources                 []Resource           `json:"resources"`
	Dependencies              []ManifestDependency `json:"dependencies"`
}

// ManifestDependency references another artifact by logical identity AND the
// exact revision selected in this release (required by the manifest format).
type ManifestDependency struct {
	Kind             string `json:"kind"`
	ArtifactType     string `json:"artifactType"`
	ArtifactRevision string `json:"artifactRevision"`
}

// SchemaContextBind maps a schema revision to its context revisions.
type SchemaContextBind struct {
	SchemaRevision   string   `json:"schemaRevision"`
	ContextRevisions []string `json:"contextRevisions"`
}

// URICatalogEntry maps a resolvable URI/IRI to an artifact revision.
type URICatalogEntry struct {
	URI              string `json:"uri"`
	ArtifactRevision string `json:"artifactRevision"`
	Resource         string `json:"resource,omitempty"`
}

// StorageEntry maps a canonical schema to its OCG stores.
type StorageEntry struct {
	Kind         string   `json:"kind"`
	ArtifactType string   `json:"artifactType"`
	Stores       []string `json:"stores"`
}

// Changes is the deterministic change summary.
type Changes struct {
	Summary               string `json:"summary,omitempty"`
	Compatibility         string `json:"compatibility"`
	Artifacts             []any  `json:"artifacts"`
	SchemaContextBindings []any  `json:"schemaContextBindings"`
	URICatalog            []any  `json:"uriCatalog"`
	StorageCatalog        []any  `json:"storageCatalog"`
}

// ManifestOptions are the release-time inputs the publisher supplies.
type ManifestOptions struct {
	SchemaVersion  string
	Source         Source
	RegistryOrigin string  // base for canonicalUri, e.g. https://operational-context-graph.dev
	FormatSchemaID string  // $schema of the manifest format
	Ledger         *Ledger // revision ledger; carries ULIDs forward across releases
}

// BuildManifest assembles the full manifest from the release input. It is a
// first release: previousRelease is null and changes.compatibility is initial.
// Non-initial diffing is deferred (needs the prior manifest + the manifest Diff).
//
// Each artifact's revision is an opaque ULID carried by opts.Ledger: minted on
// first appearance or on a content change, reused while the content is
// unchanged. The ledger is updated in place; the caller persists it after a
// successful build. The content digest (payload.digest) is a separate value and
// is unchanged by this.
func BuildManifest(in Input, opts ManifestOptions) (Manifest, error) {
	if opts.RegistryOrigin == "" {
		return Manifest{}, fmt.Errorf("registry origin is required for canonicalUri")
	}
	if opts.Ledger == nil {
		return Manifest{}, fmt.Errorf("revision ledger is required to assign artifact revisions")
	}
	// A non-initial release must advance the schemaVersion past the predecessor's.
	// previousRelease binds the chain, so re-publishing the same or an earlier
	// version would collide with history the Registry already holds. The first
	// release (nil predecessor) has nothing to advance past.
	if prior := opts.Ledger.Prior(); prior != nil {
		cmp, err := compareSemver(opts.SchemaVersion, prior.SchemaVersion)
		if err != nil {
			return Manifest{}, fmt.Errorf("compare schemaVersion to previous release: %w", err)
		}
		if cmp <= 0 {
			return Manifest{}, fmt.Errorf("schemaVersion %q does not advance past the previous release %q", opts.SchemaVersion, prior.SchemaVersion)
		}
	}
	origin := strings.TrimRight(opts.RegistryOrigin, "/")

	// Resolve each artifact's revision through the ledger (mint-on-change,
	// reuse-while-unchanged) and index it by (kind, artifactType) so a
	// DEPENDENCY on another artifact can resolve that target's revision — a
	// dependency names {kind, artifactType}, not bytes.
	type resolved struct {
		revision     string
		createdUnder string
	}
	resolvedBy := map[string]resolved{}
	revByKey := map[string]string{}
	for _, a := range in.Artifacts {
		rev, createdUnder, _, err := opts.Ledger.Resolve(a.Kind, a.ArtifactType, a.Payload.Digest, opts.SchemaVersion)
		if err != nil {
			return Manifest{}, err
		}
		resolvedBy[a.Kind+"/"+a.ArtifactType] = resolved{rev, createdUnder}
		revByKey[a.Kind+"/"+a.ArtifactType] = rev
	}

	var arts []ManifestArtifact
	schemaRev := map[string]string{}  // artifactType -> revision (schema kind)
	contextRev := map[string]string{} // artifactType -> revision (context kind)
	var uri []URICatalogEntry
	var storage []StorageEntry

	for _, a := range in.Artifacts {
		r := resolvedBy[a.Kind+"/"+a.ArtifactType]
		rev := r.revision // opaque ULID from the ledger
		canonical := fmt.Sprintf("%s/v1/resources/%s/%s/%s", origin, a.Kind, a.ArtifactType, rev)

		deps, err := resolveDeps(a.Dependencies, revByKey)
		if err != nil {
			return Manifest{}, fmt.Errorf("%s/%s: %w", a.Kind, a.ArtifactType, err)
		}

		ma := ManifestArtifact{
			Kind:                      a.Kind,
			ArtifactType:              a.ArtifactType,
			ArtifactRevision:          rev,
			CreatedUnderSchemaVersion: r.createdUnder,
			SchemaClass:               a.SchemaClass,
			CanonicalURI:              canonical,
			Payload:                   a.Payload,
			Resources:                 a.Resources,
			Dependencies:              deps,
		}
		if a.Kind == "source-mapping" {
			ma.TargetSchemaVersion = opts.SchemaVersion
		}
		arts = append(arts, ma)

		switch a.Kind {
		case "schema":
			schemaRev[a.ArtifactType] = rev
			if len(a.Stores) > 0 {
				stores := append([]string(nil), a.Stores...)
				sort.Strings(stores)
				storage = append(storage, StorageEntry{
					Kind:         "schema",
					ArtifactType: a.ArtifactType,
					Stores:       stores,
				})
			}
		case "context":
			contextRev[a.ArtifactType] = rev
		}
		uri = append(uri, URICatalogEntry{URI: canonical, ArtifactRevision: rev})
		// The payload document identifier ($id) is a resolvable URI the format
		// requires in the catalog, alongside the canonicalUri. Only schema payloads
		// carry an absolute $id; contexts resolve through @context, not a catalog key.
		if a.DocumentID != "" && a.DocumentID != canonical {
			uri = append(uri, URICatalogEntry{URI: a.DocumentID, ArtifactRevision: rev})
		}
	}

	bindings, err := buildBindings(in, schemaRev, contextRev)
	if err != nil {
		return Manifest{}, err
	}

	sort.Slice(arts, func(i, j int) bool {
		if arts[i].Kind != arts[j].Kind {
			return arts[i].Kind < arts[j].Kind
		}
		return arts[i].ArtifactType < arts[j].ArtifactType
	})
	sort.Slice(uri, func(i, j int) bool { return uri[i].URI < uri[j].URI })
	uri, err = dedupURICatalog(uri)
	if err != nil {
		return Manifest{}, err
	}
	sort.Slice(storage, func(i, j int) bool {
		if storage[i].Kind != storage[j].Kind {
			return storage[i].Kind < storage[j].Kind
		}
		return storage[i].ArtifactType < storage[j].ArtifactType
	})
	// Every catalog is a REQUIRED array in the meta-schema. A nil slice marshals
	// as JSON null and fails validation, so normalize empties to [].
	if arts == nil {
		arts = []ManifestArtifact{}
	}
	if uri == nil {
		uri = []URICatalogEntry{}
	}
	if storage == nil {
		storage = []StorageEntry{}
	}
	if bindings == nil {
		bindings = []SchemaContextBind{}
	}

	return Manifest{
		Schema:                opts.FormatSchemaID,
		FormatVersion:         string(manifestpkg.FormatVersion),
		SchemaVersion:         opts.SchemaVersion,
		PreviousRelease:       opts.Ledger.Prior(),
		Source:                opts.Source,
		Artifacts:             arts,
		SchemaContextBindings: bindings,
		URICatalog:            uri,
		StorageCatalog:        storage,
		// changes is optional and the publication pipeline / registry computes
		// it against previousRelease. We defer it entirely and omit the key.
		Changes: nil,
	}, nil
}

// resolveDeps enriches each provider dependency with the exact revision of the
// target artifact in this release. Every dependency target must be a selected
// artifact; an unresolved target is a closure error.
func resolveDeps(deps []Dependency, revByKey map[string]string) ([]ManifestDependency, error) {
	out := []ManifestDependency{}
	for _, d := range deps {
		rev, ok := revByKey[d.Kind+"/"+d.ArtifactType]
		if !ok {
			return nil, fmt.Errorf("dependency %s/%s is not a selected artifact in this release", d.Kind, d.ArtifactType)
		}
		out = append(out, ManifestDependency{
			Kind:             d.Kind,
			ArtifactType:     d.ArtifactType,
			ArtifactRevision: rev,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		if out[i].ArtifactType != out[j].ArtifactType {
			return out[i].ArtifactType < out[j].ArtifactType
		}
		return out[i].ArtifactRevision < out[j].ArtifactRevision
	})
	return out, nil
}

// dedupURICatalog collapses repeated URI entries in a URI-sorted catalog. A
// schema's documentId can equal another entry's URI, so the same resolvable URI
// can be added twice; the meta-schema expects each URI to resolve once. Entries
// that share a URI and resolve to the same revision collapse to one. Entries
// that share a URI but resolve to different revisions are a real conflict and
// return an error rather than silently dropping one. The input must be sorted by
// URI so duplicates are adjacent. BuildManifest keys every entry on URI and
// revision only, so those two fields decide identity here.
func dedupURICatalog(entries []URICatalogEntry) ([]URICatalogEntry, error) {
	out := entries[:0:0]
	for _, e := range entries {
		if n := len(out); n > 0 && out[n-1].URI == e.URI {
			prev := out[n-1]
			if prev.ArtifactRevision != e.ArtifactRevision {
				return nil, fmt.Errorf("uriCatalog URI %q maps to conflicting revisions %q and %q", e.URI, prev.ArtifactRevision, e.ArtifactRevision)
			}
			continue
		}
		out = append(out, e)
	}
	return out, nil
}

// buildBindings pairs each context (by its x-describes target schema) with that
// schema's revision. The release Input does not carry x-describes, so bindings
// are derived from the artifact identities available: a context named for a
// schema binds to that schema. This mirrors the authored x-describes rule
// (context artifactType == the schema it annotates).
//
// A context whose target schema is not selected in this release is a release
// closure error: the context would ship without a binding and reference a schema
// absent from the release. It returns an error rather than silently dropping the
// binding.
func buildBindings(in Input, schemaRev, contextRev map[string]string) ([]SchemaContextBind, error) {
	var out []SchemaContextBind
	for ctxType, cRev := range contextRev {
		sRev, ok := schemaRev[ctxType]
		if !ok {
			return nil, fmt.Errorf("context %q describes a schema that is not selected in this release", ctxType)
		}
		out = append(out, SchemaContextBind{
			SchemaRevision:   sRev,
			ContextRevisions: []string{cRev},
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].SchemaRevision < out[j].SchemaRevision })
	return out, nil
}

// JCS serializes the manifest with RFC 8785 canonicalization (sorted object
// members, no BOM, no trailing newline). Array order is set by BuildManifest.
func (m Manifest) JCS() ([]byte, error) {
	raw, err := json.Marshal(m)
	if err != nil {
		return nil, fmt.Errorf("marshal manifest: %w", err)
	}
	canonical, err := jcs.Transform(raw)
	if err != nil {
		return nil, fmt.Errorf("jcs transform: %w", err)
	}
	return canonical, nil
}
