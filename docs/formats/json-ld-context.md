# JSON-LD context format

A context artifact is a JSON-LD context document. It maps canonical properties to
external vocabulary IRIs. Authors write it in YAML; the converter produces the JSON.

## Files

A context artifact lives under `artifacts/context/<type>/`. The only file is
`context.yaml`; the tooling derives the artifact's identity from it.

## context.yaml

`context.yaml` MUST contain a top-level `@context` key. The value MUST be a valid
JSON-LD context. The validator parses it with a JSON-LD processor.

The Schema Registry's
[`schema-artifacts` package](https://github.com/operational-context-graph/operational-context-graph/tree/main/services/schema-registry/pkg/schema-artifacts/artifact)
validates the payload format.

Placeholder IRIs are acceptable in the first pass. The document MUST still parse as a
valid JSON-LD context.

## Identity

A context declares the canonical schema it annotates with `x-describes`, a top-level key
holding that schema's `$id`. The tooling derives the context's identity from it:

| Field | Source |
| --- | --- |
| `kind` | The payload filename. A `context.yaml` is a context. |
| `artifactType` | The type segment of the `x-describes` `$id`, for example `load-balancer`. |

```yaml
x-describes: "https://operational-context-graph.dev/schema/load-balancer"
"@context":
  name: "schema:name"
```

`x-describes` sits beside `@context`; JSON-LD ignores the extra key, so the document
stays a valid context. Validation confirms the referenced schema exists, so a context
cannot dangle. A context has no `schemaClass`; that applies to schema artifacts only.

A context's identity is a relationship ("the context for load-balancer"), not a
standalone name, because a JSON-LD context has no `$id` of its own.
