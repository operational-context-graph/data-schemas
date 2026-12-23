// Package convert turns authored YAML into deterministic JSON.
//
// Conversion runs the YAML feature checks first, then decodes and marshals.
// encoding/json sorts object keys, so the output bytes are deterministic for a
// given input. The output bytes are hashed for artifact revisions and the
// release manifest, so determinism is a correctness property, not a convenience.
package convert

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"

	yaml "go.yaml.in/yaml/v3"

	"github.com/operational-context-graph/data-schemas/tools/pkg/yamlfeatures"
)

// Bytes converts authored YAML to JSON. It rejects any disallowed YAML feature
// before conversion.
func Bytes(src []byte) ([]byte, error) {
	if err := yamlfeatures.Check(src); err != nil {
		return nil, err
	}
	var decoded any
	if err := yaml.Unmarshal(src, &decoded); err != nil {
		return nil, fmt.Errorf("decode yaml: %w", err)
	}
	decoded = normalize(decoded)
	return EncodeJSON(decoded)
}

// EncodeJSON serializes a value with the same deterministic settings this
// package uses for YAML conversion: encoding/json sorts object keys, HTML
// escaping is off, and the trailing newline is trimmed. A caller that unmarshals
// Bytes output, edits it, and re-encodes through EncodeJSON reproduces the exact
// convention, so the re-encoded bytes stay byte-identical to a direct
// conversion. Digests are computed over these bytes, so one encoder is the
// single source of truth.
func EncodeJSON(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, fmt.Errorf("encode json: %w", err)
	}
	// Encoder.Encode appends a trailing newline; trim it so the bytes are the
	// exact document.
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

// File converts the YAML file at path to JSON.
func File(path string) ([]byte, error) {
	src, err := os.ReadFile(path) //nolint:gosec // path is a CLI-supplied artifact file; reading arbitrary paths is the tool's purpose
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	b, err := Bytes(src)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return b, nil
}

// normalize walks the decoded value recursively. yaml.v3 decodes mappings into
// map[string]any for a generic target, so only that map type and slices need
// handling. The recursion is kept so nested values are visited uniformly.
func normalize(v any) any {
	switch t := v.(type) {
	case map[string]any:
		for k, val := range t {
			t[k] = normalize(val)
		}
		return t
	case []any:
		for i, val := range t {
			t[i] = normalize(val)
		}
		return t
	default:
		return v
	}
}
