package validate

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/operational-context-graph/data-schemas/tools/pkg/convert"
	"github.com/operational-context-graph/data-schemas/tools/pkg/digest"
)

// descriptor is the subset of a source mapping descriptor this validator reads.
type descriptor struct {
	Schema        string `json:"$schema"`
	FormatVersion string `json:"formatVersion"`
	ID            string `json:"id"`
	SourceSchema  struct {
		ID string `json:"id"`
	} `json:"sourceSchema"`
	Programs struct {
		Condition       *program         `json:"condition"`
		Transformations []transformation `json:"transformations"`
	} `json:"programs"`
}

type program struct {
	ProgramRef    string `json:"programRef"`
	ProgramDigest string `json:"programDigest"`
}

type transformation struct {
	program
	TargetSchema struct {
		ID string `json:"id"`
	} `json:"targetSchema"`
	Cardinality string `json:"cardinality"`
}

// MetaSchemas holds the parsed meta-schema documents the descriptor validator
// needs, loaded once from the schemas/ directory.
type MetaSchemas struct {
	Descriptor any
	OcgDsl     any
}

// LoadMetaSchemas reads the descriptor and ocg-dsl meta-schemas from dir.
func LoadMetaSchemas(dir string) (MetaSchemas, error) {
	var ms MetaSchemas
	var err error
	if ms.Descriptor, err = readJSON(filepath.Join(dir, "source-mapping-descriptor.schema.json")); err != nil {
		return ms, err
	}
	if ms.OcgDsl, err = readJSON(filepath.Join(dir, "ocg-dsl.schema.json")); err != nil {
		return ms, err
	}
	return ms, nil
}

func readJSON(path string) (any, error) {
	b, err := os.ReadFile(path) //nolint:gosec // path is a meta-schema file under schemas/
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	return v, nil
}

// DescriptorValidatorImpl implements DescriptorValidator.
type DescriptorValidatorImpl struct {
	Meta MetaSchemas
}

// ValidateDescriptor runs the full descriptor check for the source mapping in
// dir: meta-schema conformance, program digest integrity, ocg-dsl structure,
// JSON Pointer form, and schema reference resolution.
func (d DescriptorValidatorImpl) ValidateDescriptor(dir string, known KnownArtifacts) error {
	descPath := filepath.Join(dir, "descriptor.yaml")
	descJSON, err := convert.File(descPath)
	if err != nil {
		return err
	}

	// Meta-schema conformance.
	var descAny any
	if err := json.Unmarshal(descJSON, &descAny); err != nil {
		return fmt.Errorf("%s: %w", descPath, err)
	}
	if err := MetaSchemaValidate(d.Meta.Descriptor, descAny, "descriptor"); err != nil {
		return fmt.Errorf("%s: %w", descPath, err)
	}

	var desc descriptor
	if err := json.Unmarshal(descJSON, &desc); err != nil {
		return fmt.Errorf("%s: %w", descPath, err)
	}

	// Source schema reference resolves.
	if !known.SourceSchemas[desc.SourceSchema.ID] {
		return fmt.Errorf("%s: sourceSchema.id %q does not resolve to a known source-record schema", descPath, desc.SourceSchema.ID)
	}

	// Condition program (optional).
	if desc.Programs.Condition != nil {
		if err := d.checkProgram(dir, *desc.Programs.Condition); err != nil {
			return fmt.Errorf("%s: condition: %w", descPath, err)
		}
	}

	// Transformation programs. A target MUST be a canonical schema
	// (entity-type or edge-type), never a source-record schema.
	for i, t := range desc.Programs.Transformations {
		if known.SourceSchemas[t.TargetSchema.ID] && !known.TargetSchemas[t.TargetSchema.ID] {
			return fmt.Errorf("%s: transformations[%d].targetSchema.id %q is a source-record schema; a transformation MUST target a canonical schema", descPath, i, t.TargetSchema.ID)
		}
		if !known.TargetSchemas[t.TargetSchema.ID] {
			return fmt.Errorf("%s: transformations[%d].targetSchema.id %q does not resolve to a known canonical schema", descPath, i, t.TargetSchema.ID)
		}
		if err := d.checkProgram(dir, t.program); err != nil {
			return fmt.Errorf("%s: transformations[%d]: %w", descPath, i, err)
		}
	}
	return nil
}

// checkProgram verifies the digest and ocg-dsl structure of one program.
func (d DescriptorValidatorImpl) checkProgram(dir string, p program) error {
	progPath, err := safeJoin(dir, p.ProgramRef)
	if err != nil {
		return err
	}

	// Digest integrity: the recorded digest must equal the hash of the exact
	// program bytes.
	got, err := digest.File(progPath)
	if err != nil {
		return err
	}
	if got != p.ProgramDigest {
		return fmt.Errorf("programDigest mismatch for %s: recorded %s, computed %s", p.ProgramRef, p.ProgramDigest, got)
	}

	// ocg-dsl structural conformance.
	progBytes, err := os.ReadFile(progPath) //nolint:gosec // progPath is a program file referenced by a descriptor within the artifacts tree
	if err != nil {
		return fmt.Errorf("read %s: %w", progPath, err)
	}
	var progAny any
	if err := json.Unmarshal(progBytes, &progAny); err != nil {
		return fmt.Errorf("parse %s: %w", progPath, err)
	}
	if err := MetaSchemaValidate(d.Meta.OcgDsl, progAny, "ocg-dsl"); err != nil {
		return fmt.Errorf("%s: %w", p.ProgramRef, err)
	}

	// The ocg-dsl meta-schema's `target` pattern is the single authority on
	// JSON Pointer form (RFC 6901). It ran above, so no separate Go check is
	// needed here; a parallel check would duplicate the rule and could drift.
	return nil
}

// safeJoin joins a descriptor-supplied reference to its directory and confirms
// the result stays inside that directory. A descriptor is untrusted authored
// content, so a programRef such as ../../etc/passwd must not let the tool read
// outside the artifact directory.
func safeJoin(dir, ref string) (string, error) {
	if filepath.IsAbs(ref) {
		return "", fmt.Errorf("programRef %q must be a relative path", ref)
	}
	joined := filepath.Join(dir, ref)

	// Lexical containment: the cleaned join must stay under dir.
	rel, err := filepath.Rel(dir, joined)
	if err != nil {
		return "", fmt.Errorf("programRef %q is not within the mapping directory: %w", ref, err)
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("programRef %q escapes the mapping directory", ref)
	}

	// Symlink containment: a symlink inside the mapping directory could still
	// point outside it. Resolve both paths and re-check. If the program file
	// does not exist yet, skip this step and let the later read report it.
	if _, statErr := os.Lstat(joined); statErr == nil {
		realJoined, err := filepath.EvalSymlinks(joined)
		if err != nil {
			return "", fmt.Errorf("programRef %q: %w", ref, err)
		}
		realDir, err := filepath.EvalSymlinks(dir)
		if err != nil {
			return "", fmt.Errorf("mapping directory %q: %w", dir, err)
		}
		realRel, err := filepath.Rel(realDir, realJoined)
		if err != nil || realRel == ".." || strings.HasPrefix(realRel, ".."+string(filepath.Separator)) {
			return "", fmt.Errorf("programRef %q resolves outside the mapping directory via a symlink", ref)
		}
	}

	return joined, nil
}
