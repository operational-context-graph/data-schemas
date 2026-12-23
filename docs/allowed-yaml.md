# Allowed YAML — authoring rules

Artifacts in this repository are authored in YAML and converted to JSON. To make that
conversion deterministic, reproducible, and precision-preserving, authored YAML is
restricted to a safe subset. This page is the allow-list for authors; the converter
rejects anything outside it.

Status: proposed, pending architect confirmation. The authoritative source is the
Schema Authoring Environment design document, section "Authored YAML constraints"
(`content/Architecture/Software-Design/Operational-Context-Graph/schema-registry/schema-authoring-environment.md`
in the autonomous-operations docs repository). Keep this page in sync with it. The
constraint set originates in ADR adr-017 (Schema Artifacts), which named "no implicit
type coercion" and "no anchors/aliases" and left the full set open.

## Allowed

Use only these YAML constructs in authored artifacts:

- Block mappings with **string keys**, quoted when there is any ambiguity.
- Block and flow sequences.
- Scalars: strings, integers, floats, booleans (`true` / `false` only), and `null`.
- Comments (`#`).
- Multi-line scalars (block `|` and `>`) for long string values.

Quote a scalar whenever its unquoted form could be read as another type. For example,
write `"010"`, `"0x10"`, `"1.0"` when you mean the string, not the octal, hexadecimal,
or number.

## Disallowed

The converter rejects these. Each would make the JSON output ambiguous or
non-reproducible.

| Disallowed | Example | Why |
| --- | --- | --- |
| Anchors and aliases | `&a`, `*a` | Reuse by reference produces non-local structure that does not map directly to JSON. |
| Merge keys | `<<: *base` | Build on anchors; the merged result depends on resolution order. |
| Custom and explicit tags | `!!str`, `!foo` | Inject non-JSON types; the JSON output is then not well defined. |
| Implicit type coercion | bare `010`, `0x10` | A non-decimal integer literal is read with a different value than its text (`010` is 8, `0x10` is 16). Quote it to keep the string. |
| Non-string mapping keys | `1: x`, `true: x`, `[a]: x` | JSON object keys are strings; a non-string key cannot convert without an implicit cast. |
| Non-finite numbers | `.inf`, `-.inf`, `.nan` | Not valid JSON values; conversion fails. |

The converter follows the YAML 1.2 core schema. Bare `yes`, `on`, `off`, and `no`
already resolve to strings, so they need no restriction. Quote a scalar when its
unquoted form would read as a non-decimal number or a boolean.

## Numbers

Numbers follow JSON number semantics. Do not rely on the lexical form of a number
being preserved through conversion. For example, `1.10` becomes `1.1`, and an exponent
form such as `1e3` becomes `1000`. An extreme exponent follows the same rule: `1e-400`
converts to `0` and `1e400` is kept as text, per IEEE 754 and JSON. Where the exact
value or text matters, author it as a quoted string.

## Why these rules exist

The same authored YAML must produce byte-identical JSON on an author's machine, in CI,
and in the release job, because the resulting bytes are hashed for the artifact's content
digest and the release manifest. Any construct whose JSON output depends on hidden
state (anchors, merge order), injects a non-JSON type (tags, inf/nan), or coerces types
implicitly would break that guarantee.
