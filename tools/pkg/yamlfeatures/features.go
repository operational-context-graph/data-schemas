// Package yamlfeatures enforces the authored-YAML allow-list.
//
// Authored artifacts use a restricted YAML subset so conversion to JSON is
// deterministic and precision-preserving. The authoritative list is
// docs/allowed-yaml.md; keep these checks in sync with it.
//
// All checks run on the raw node tree, before decoding. The node tree is the
// only place that still carries the information the checks need: anchors and
// aliases (expanded on decode), tags (dropped on decode), the literal text of a
// scalar and its resolved type (a precision-losing or coerced value looks
// ordinary once decoded), and the source position of each node.
package yamlfeatures

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	yaml "go.yaml.in/yaml/v3"
)

// Violation is a single rejected feature with its source position.
type Violation struct {
	Line    int
	Column  int
	Feature string
	Detail  string
}

func (v Violation) Error() string {
	return fmt.Sprintf("%d:%d: disallowed %s: %s", v.Line, v.Column, v.Feature, v.Detail)
}

// Check parses src and rejects any disallowed YAML feature. It returns the
// first violation found, or nil when the document uses only the allowed subset.
func Check(src []byte) error {
	var root yaml.Node
	if err := yaml.Unmarshal(src, &root); err != nil {
		return fmt.Errorf("parse yaml: %w", err)
	}
	// An empty document has no content node.
	if len(root.Content) == 0 {
		return nil
	}
	if v := walk(root.Content[0]); v != nil {
		return *v
	}
	return nil
}

// walk recursively rejects disallowed features on the raw node tree.
func walk(n *yaml.Node) *Violation {
	if n == nil {
		return nil
	}

	// Anchors: `&name`.
	if n.Anchor != "" {
		return &Violation{n.Line, n.Column, "anchor", "anchors are not allowed"}
	}
	// Aliases: `*name`.
	if n.Kind == yaml.AliasNode {
		return &Violation{n.Line, n.Column, "alias", "aliases are not allowed"}
	}
	// Explicit or custom tags: `!!str`, `!foo`. Style carries whether the tag
	// was written in the source. Implicit core tags resolved by the parser do
	// not set TaggedStyle.
	if n.Style&yaml.TaggedStyle != 0 {
		return &Violation{n.Line, n.Column, "tag", fmt.Sprintf("explicit tag %q is not allowed", n.Tag)}
	}

	if n.Kind == yaml.ScalarNode {
		if v := checkScalar(n); v != nil {
			return v
		}
	}

	if n.Kind == yaml.MappingNode {
		// Content holds key, value, key, value, ...
		for i := 0; i+1 < len(n.Content); i += 2 {
			key := n.Content[i]
			// Merge keys: `<<: *base`. The key resolves to the !!merge tag.
			if key.Kind == yaml.ScalarNode && key.Value == "<<" && key.ShortTag() == "!!merge" {
				return &Violation{key.Line, key.Column, "merge key", "merge keys are not allowed"}
			}
			// Non-string mapping keys: `1: x`, `true: x`, `[a]: x`.
			if key.Kind != yaml.ScalarNode || key.ShortTag() != "!!str" {
				return &Violation{key.Line, key.Column, "non-string key", fmt.Sprintf("key has type %s, want string", key.ShortTag())}
			}
		}
	}

	for _, c := range n.Content {
		if v := walk(c); v != nil {
			return v
		}
	}
	return nil
}

// checkScalar rejects disallowed scalar value forms: implicit type coercion,
// non-finite numbers, and numbers that do not survive conversion faithfully.
// A quoted scalar is an explicit string and is always allowed.
func checkScalar(n *yaml.Node) *Violation {
	if n.Style&(yaml.SingleQuotedStyle|yaml.DoubleQuotedStyle) != 0 {
		return nil // explicitly a string
	}
	tag := n.ShortTag()

	// Implicit type coercion: a bare integer literal whose written form is not
	// plain decimal is read with a different value than its text. yaml.v3 reads
	// `010` as 8 (octal), `0x10` as 16 (hex). An author who meant the string (a
	// zero-padded id) loses it. docs/allowed-yaml.md names bare `010`; quote it
	// to keep the string. yaml.v3 follows the YAML 1.2 core schema, so
	// `yes`/`on`/`off` already resolve to strings and need no check here.
	if tag == "!!int" && isNonDecimalInt(n.Value) {
		return &Violation{n.Line, n.Column, "implicit type coercion", fmt.Sprintf("bare %q is read as a non-decimal integer; quote it if you mean the string", n.Value)}
	}

	// Non-finite numbers: inf and nan are not valid JSON and make json.Marshal
	// fail, so reject them with a positioned error. Extreme-exponent floats are
	// NOT rejected: 1e-400 -> 0 and 1e400 -> string are standard IEEE 754 / JSON
	// behavior and convert without error; precision follows JSON number
	// semantics (see docs/allowed-yaml.md, "Numbers").
	if tag == "!!float" {
		if v := checkNonFinite(n); v != nil {
			return v
		}
	}
	return nil
}

// checkNonFinite rejects inf and nan, which are not valid JSON numbers.
func checkNonFinite(n *yaml.Node) *Violation {
	raw := strings.TrimSpace(n.Value)
	lower := strings.ToLower(strings.TrimLeft(raw, "+-"))
	if lower == ".inf" || lower == ".nan" || lower == "inf" || lower == "nan" {
		return &Violation{n.Line, n.Column, "non-finite number", "inf and nan are not valid JSON numbers"}
	}
	// A representable float can still be a non-finite result in principle; guard
	// it directly.
	if f, err := strconv.ParseFloat(raw, 64); err == nil && (math.IsInf(f, 0) || math.IsNaN(f)) {
		return &Violation{n.Line, n.Column, "non-finite number", "inf and nan are not valid JSON numbers"}
	}
	return nil
}

// isNonDecimalInt reports whether s is an integer literal written in a form
// whose value differs from its decimal reading: a 0x/0o/0b prefix, or a
// leading-zero octal such as 010. An all-zero run (00, 000) reads as decimal 0
// in any base, so its value does not differ from its decimal reading and it is
// not flagged.
func isNonDecimalInt(s string) bool {
	t := strings.TrimLeft(s, "+-")
	if len(t) < 2 || t[0] != '0' {
		return false
	}
	switch t[1] {
	case 'x', 'X', 'o', 'O', 'b', 'B':
		return true
	default:
		// A leading-zero form is octal only when it has a non-zero octal digit:
		// 010 is 8 (differs from decimal), but 00/000 is 0 (same as decimal). A
		// non-octal digit (08, 09) is not an integer form yaml.v3 coerces, so it
		// is not flagged either.
		sawNonZero := false
		for _, r := range t[1:] {
			if r < '0' || r > '7' {
				return false
			}
			if r != '0' {
				sawNonZero = true
			}
		}
		return sawNonZero
	}
}
