package release

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/operational-context-graph/data-schemas/tools/pkg/artifact"
	"github.com/operational-context-graph/data-schemas/tools/pkg/convert"
	"github.com/operational-context-graph/data-schemas/tools/pkg/digest"

	schemaartifact "github.com/operational-context-graph/operational-context-graph/services/schema-registry/pkg/schema-artifacts/artifact"
	sourcemapping "github.com/operational-context-graph/operational-context-graph/services/schema-registry/pkg/schema-artifacts/source-mapping"
)

// buildEntry builds one artifact entry: payload byte descriptor, resources
// (source-mapping programs), and dependencies.
func buildEntry(a artifact.Artifact, root string) (Artifact, error) {
	switch a.Kind {
	case artifact.KindSchema:
		return buildSchemaEntry(a, root)
	case artifact.KindContext:
		return buildContextEntry(a, root)
	case artifact.KindSourceMapping:
		return buildMappingEntry(a, root)
	default:
		return Artifact{}, fmt.Errorf("%s: unknown kind %q", a.Dir, a.Kind)
	}
}

func buildSchemaEntry(a artifact.Artifact, root string) (Artifact, error) {
	payload, err := payloadFromYAML(a.PayloadFile, root, schemaartifact.SchemaMediaType)
	if err != nil {
		return Artifact{}, err
	}
	return Artifact{
		Kind:         string(a.Kind),
		ArtifactType: a.Meta.ArtifactType,
		SchemaClass:  a.Meta.SchemaClass,
		DocumentID:   a.Meta.ID,
		Stores:       a.Meta.Stores,
		Payload:      payload,
		Resources:    []Resource{},
		Dependencies: []Dependency{},
	}, nil
}

func buildContextEntry(a artifact.Artifact, root string) (Artifact, error) {
	payload, err := payloadFromYAML(a.PayloadFile, root, schemaartifact.ContextMediaType)
	if err != nil {
		return Artifact{}, err
	}
	return Artifact{
		Kind:         string(a.Kind),
		ArtifactType: a.Meta.ArtifactType,
		Payload:      payload,
		Resources:    []Resource{},
		Dependencies: []Dependency{},
	}, nil
}

func buildMappingEntry(a artifact.Artifact, root string) (Artifact, error) {
	d, err := parseDescriptor(a.DescriptorFile)
	if err != nil {
		return Artifact{}, err
	}

	// Resolve every program file once; the payload digest and the program
	// resources both derive from these exact bytes.
	programs, err := ResolvePrograms(a.Dir, root, d)
	if err != nil {
		return Artifact{}, err
	}

	// Payload is the descriptor converted to JSON, with each program reference's
	// programDigest injected. The injected digest binds the program's exact bytes
	// into the descriptor, so the payload digest (and the carried revision) change
	// when a program file changes, even if the authored descriptor does not.
	payload, err := mappingPayload(a.DescriptorFile, root, programs)
	if err != nil {
		return Artifact{}, err
	}

	resources := buildProgramResources(programs)

	deps := mappingDependencies(d)

	return Artifact{
		Kind:         string(a.Kind),
		ArtifactType: d.ID,
		Payload:      payload,
		Resources:    resources,
		Dependencies: deps,
	}, nil
}

// mappingPayload builds the descriptor payload byte descriptor from the
// descriptor JSON with programDigest injected. The bundle content for the
// descriptor is derived from the same injected bytes, so the manifest payload
// digest and the shipped descriptor bytes agree.
func mappingPayload(descriptorPath, root string, programs []ResolvedProgram) (Byte, error) {
	jsonBytes, err := descriptorJSONWith(descriptorPath, programs)
	if err != nil {
		return Byte{}, err
	}
	bp, err := BundlePath(root, ReplaceExt(descriptorPath, ".json"))
	if err != nil {
		return Byte{}, err
	}
	return Byte{
		MediaType:  sourcemapping.DescriptorMediaType,
		Digest:     digest.Bytes(jsonBytes),
		Size:       int64(len(jsonBytes)),
		BundlePath: bp,
	}, nil
}

// ResolveProgramFiles parses a source-mapping descriptor and reads every
// program file it references, once each. descriptorPath is the descriptor YAML;
// dir is the mapping directory holding the program files; root is the artifact
// tree root used for each program's bundle path. The bundle step uses it to
// ship program bytes and bind their digests from a single read.
func ResolveProgramFiles(descriptorPath, dir, root string) ([]ResolvedProgram, error) {
	d, err := parseDescriptor(descriptorPath)
	if err != nil {
		return nil, err
	}
	return ResolvePrograms(dir, root, d)
}

// ResolveMapping reads a source mapping's program files once and returns both
// the resolved programs and the descriptor JSON with each programDigest injected
// from those exact bytes. descriptorPath is the descriptor YAML; dir is the
// mapping directory holding the program files; root is the artifact tree root
// used for each program's bundle path. The generate path calls this so the
// copied program bytes and the descriptor's programDigest derive from one read.
func ResolveMapping(descriptorPath, dir, root string) ([]ResolvedProgram, []byte, error) {
	programs, err := ResolveProgramFiles(descriptorPath, dir, root)
	if err != nil {
		return nil, nil, err
	}
	descJSON, err := descriptorJSONWith(descriptorPath, programs)
	if err != nil {
		return nil, nil, err
	}
	return programs, descJSON, nil
}

// descriptorJSONWith converts the authored descriptor YAML to JSON and injects
// each resolved program's digest. It is the shared core of ResolveMapping and
// mappingPayload, so both bind digests from the same resolved program bytes.
func descriptorJSONWith(descriptorPath string, programs []ResolvedProgram) ([]byte, error) {
	jsonBytes, err := convert.File(descriptorPath)
	if err != nil {
		return nil, err
	}
	var doc map[string]any
	if err := json.Unmarshal(jsonBytes, &doc); err != nil {
		return nil, fmt.Errorf("parse descriptor %s: %w", descriptorPath, err)
	}
	if err := bindProgramDigests(doc, programDigestMap(programs)); err != nil {
		return nil, fmt.Errorf("%s: %w", descriptorPath, err)
	}
	return convert.EncodeJSON(doc)
}

// ResolvedProgram is one program file read once, with every value derived from
// those exact bytes. A single read per file keeps the descriptor's injected
// programDigest, the manifest resource digest, and the shipped bundle bytes in
// agreement by construction.
type ResolvedProgram struct {
	Ref        string
	Bytes      []byte
	Digest     string
	Size       int64
	BundlePath string
	MediaType  string
}

// ResolvePrograms reads every program file a descriptor references, once each,
// and returns the derived values in programRefs order. CheckProgramRef guards
// each ref before any read, so a crafted ref cannot read outside the mapping
// directory. dir is the mapping directory holding the program files; root is
// the artifact tree root used to compute each bundle path. Every program value
// a caller needs (bytes, digest, size, bundle path) derives from this one read,
// so the digest a consumer binds is the digest of the exact bytes it ships.
func ResolvePrograms(dir, root string, d descriptorDoc) ([]ResolvedProgram, error) {
	refs := programRefs(d)
	out := make([]ResolvedProgram, 0, len(refs))
	for _, ref := range refs {
		if err := CheckProgramRef(ref); err != nil {
			return nil, err
		}
		path := filepath.Join(dir, ref)
		b, err := os.ReadFile(path) //nolint:gosec // ref is validated by CheckProgramRef to be a clean relative path inside the mapping dir
		if err != nil {
			return nil, fmt.Errorf("read program %s: %w", path, err)
		}
		bp, err := BundlePath(root, path)
		if err != nil {
			return nil, err
		}
		out = append(out, ResolvedProgram{
			Ref:        ref,
			Bytes:      b,
			Digest:     digest.Bytes(b),
			Size:       int64(len(b)),
			BundlePath: bp,
			MediaType:  programMediaType(ref),
		})
	}
	return out, nil
}

// programDigestMap returns a programRef -> digest map from resolved programs,
// the shape the descriptor binder consumes.
func programDigestMap(programs []ResolvedProgram) map[string]string {
	out := make(map[string]string, len(programs))
	for _, p := range programs {
		out[p.Ref] = p.Digest
	}
	return out
}

// buildProgramResources turns each resolved program into a resource with role
// program. The resource name equals the on-disk filename (the authoring rule),
// so programRef resolves to a file under the mapping directory.
func buildProgramResources(programs []ResolvedProgram) []Resource {
	out := make([]Resource, 0, len(programs))
	for _, p := range programs {
		out = append(out, Resource{
			Name: p.Ref,
			Role: string(schemaartifact.ResourceRoleProgram),
			Byte: Byte{
				MediaType:  p.MediaType,
				Digest:     p.Digest,
				Size:       p.Size,
				BundlePath: p.BundlePath,
			},
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Role != out[j].Role {
			return out[i].Role < out[j].Role
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// programRefs returns the deduped, ordered program file references in a
// descriptor: the condition program first (if any), then each transformation
// program in order. This is the single source of truth for which program files
// a mapping ships; both the manifest resources and the bundle content read it.
func programRefs(d descriptorDoc) []string {
	seen := map[string]bool{}
	var refs []string
	add := func(ref string) {
		if ref == "" || seen[ref] {
			return
		}
		seen[ref] = true
		refs = append(refs, ref)
	}
	if d.Programs.Condition != nil {
		add(d.Programs.Condition.ProgramRef)
	}
	for _, t := range d.Programs.Transformations {
		add(t.ProgramRef)
	}
	return refs
}

// mappingDependencies derives the schema dependencies: the source schema and
// every transformation target schema, deduped, by logical identity.
func mappingDependencies(d descriptorDoc) []Dependency {
	seen := map[string]bool{}
	var deps []Dependency
	add := func(id string) {
		if id == "" || seen[id] {
			return
		}
		seen[id] = true
		deps = append(deps, Dependency{Kind: string(artifact.KindSchema), ArtifactType: id})
	}
	add(d.SourceSchema.ID)
	for _, t := range d.Programs.Transformations {
		add(t.TargetSchema.ID)
	}
	sort.Slice(deps, func(i, j int) bool {
		if deps[i].Kind != deps[j].Kind {
			return deps[i].Kind < deps[j].Kind
		}
		return deps[i].ArtifactType < deps[j].ArtifactType
	})
	return deps
}

// payloadFromYAML converts a YAML payload to canonical JSON and builds its byte
// descriptor.
func payloadFromYAML(yamlPath, root, mediaType string) (Byte, error) {
	jsonBytes, err := convert.File(yamlPath)
	if err != nil {
		return Byte{}, err
	}
	bp, err := BundlePath(root, ReplaceExt(yamlPath, ".json"))
	if err != nil {
		return Byte{}, err
	}
	return Byte{
		MediaType:  mediaType,
		Digest:     digest.Bytes(jsonBytes),
		Size:       int64(len(jsonBytes)),
		BundlePath: bp,
	}, nil
}

// descriptorDoc is the subset of a descriptor the release builder reads.
type descriptorDoc struct {
	ID           string `json:"id"`
	SourceSchema struct {
		ID string `json:"id"`
	} `json:"sourceSchema"`
	Programs struct {
		Condition *struct {
			ProgramRef string `json:"programRef"`
		} `json:"condition"`
		Transformations []struct {
			ProgramRef   string `json:"programRef"`
			TargetSchema struct {
				ID string `json:"id"`
			} `json:"targetSchema"`
		} `json:"transformations"`
	} `json:"programs"`
}

func parseDescriptor(path string) (descriptorDoc, error) {
	jsonBytes, err := convert.File(path)
	if err != nil {
		return descriptorDoc{}, err
	}
	var d descriptorDoc
	if err := json.Unmarshal(jsonBytes, &d); err != nil {
		return descriptorDoc{}, fmt.Errorf("parse descriptor %s: %w", path, err)
	}
	return d, nil
}

func programMediaType(name string) string {
	if filepath.Ext(name) == ".cel" {
		return MediaTypeProgramCEL
	}
	return MediaTypeProgramSMLJSON
}

// BundlePath returns path relative to root, with / separators. It is the
// single definition of an artifact's bundlePath; the manifest and the bundle
// content both key off it, so the bundle's digest cross-check only holds
// because both use this one function.
func BundlePath(root, path string) (string, error) {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return "", fmt.Errorf("relativize %s: %w", path, err)
	}
	return filepath.ToSlash(rel), nil
}

// ReplaceExt replaces a path's extension with newExt.
func ReplaceExt(path, newExt string) string {
	return path[:len(path)-len(filepath.Ext(path))] + newExt
}

// CheckProgramRef rejects a descriptor programRef that is not a clean relative
// path confined to the mapping directory. A programRef is an authored value;
// this guard blocks a crafted ref (e.g. "../../etc/passwd" or an absolute path)
// from being read outside the mapping directory, before any os.ReadFile. It runs
// in both the manifest resource build and the bundle content derivation, so the
// two never disagree on which refs are admissible.
func CheckProgramRef(ref string) error {
	if ref == "" {
		return fmt.Errorf("empty programRef")
	}
	if strings.Contains(ref, `\`) {
		return fmt.Errorf("programRef %q contains a backslash", ref)
	}
	if filepath.IsAbs(ref) || strings.HasPrefix(ref, "/") {
		return fmt.Errorf("programRef %q is not relative", ref)
	}
	for _, seg := range strings.Split(ref, "/") {
		switch seg {
		case "", ".", "..":
			return fmt.Errorf("programRef %q has an empty, %q, or %q segment", ref, ".", "..")
		}
	}
	return nil
}
