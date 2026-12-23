# Schema artifact format

A schema artifact is a JSON Schema document. It validates either a canonical type or a
source-record shape. Authors write it in YAML; the converter produces the JSON.

## Files

A schema artifact lives under `artifacts/schema/<canonical|source>/<type>/`. The only
file is `schema.yaml`; the tooling derives the artifact's identity from it.

The `canonical/` and `source/` folders are human organization. Tooling does not read
identity from the folder name.

## schema.yaml

`schema.yaml` MUST be a valid JSON Schema Draft 2020-12 document. It MUST declare
`$schema` and `$id`. Every `$ref` MUST resolve offline. The converter rejects authored
YAML that uses a disallowed feature. See [allowed-yaml.md](../allowed-yaml.md).

The Schema Registry's
[`schema-artifacts` package](https://github.com/operational-context-graph/operational-context-graph/tree/main/services/schema-registry/pkg/schema-artifacts/artifact)
validates the payload format.

## Identity

The tooling derives a schema's identity from the document itself, not from the folder
name:

| Field | Source |
| --- | --- |
| `kind` | The payload filename. A `schema.yaml` is a schema. |
| `artifactType` | The last path segment of `$id`, for example `.../schema/load-balancer` gives `load-balancer`. |
| `schemaClass` | The authored `x-schema-class` keyword in the document. |

The `$id` carries no version. A schema is versioned at the release level (semantic
`schemaVersion` in the release manifest) and by its per-release `artifactRevision`. Do not
put a version in `$id`.

## x-schema-class

A schema MUST declare `x-schema-class` as a top-level key. It is the artifact's schema
class and is the one identity field that is not derivable from anything else.

| Value | Use |
| --- | --- |
| `entity-type` | A canonical entity (for example `device`, `load-balancer`). |
| `edge-type` | A canonical edge. |
| `source-record` | An incoming source-record shape. |

`x-schema-class` is an extension keyword. JSON Schema Draft 2020-12 ignores unknown
keywords, so the document stays valid. The `x-` prefix marks it an extension.

`schemaClass` sits at the base-model level. The specific type is the `artifactType`
value, not the class.

## x-store

A canonical schema (class `entity-type` or `edge-type`) MUST declare
`x-store`: a non-empty list of the OCG stores that accept its canonical records. The
release tooling emits these as the manifest `storageCatalog`.

```yaml
x-store:
  - data-center-inventory
```

| Store | Identifier |
| --- | --- |
| Data Center Inventory | `data-center-inventory` |
| Telemetry Store | `telemetry-store` |
| Insights Repository | `insights-repository` |
| Recorded Actions Repository | `recorded-actions-repository` |

A `source-record` schema MUST NOT declare `x-store`: it describes input data, not stored
canonical records. Like `x-schema-class`, `x-store` is an `x-` extension keyword that JSON
Schema ignores, so the document stays valid.
