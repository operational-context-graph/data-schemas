# Source mapping format

A source mapping maps a source record to a canonical record. It is one logical
artifact. It carries a descriptor, an optional condition program, and one or more
transformation programs. The programs version together with the descriptor.

## Files

A source mapping lives under `artifacts/source-mapping/<source>/<mapping>/`. Mappings
are grouped by their source schema. One source record produces several canonical
artifacts; each is its own mapping folder with its own condition.

| File | Purpose |
| --- | --- |
| `descriptor.yaml` | Identity, schema references, engine, and program bindings. |
| `transformation.json` | An ocg-dsl transformation program. At least one is required. |
| `condition.ocgdsl` | An optional ocg-dsl condition program. |

A source mapping's metadata is its `descriptor.yaml`.

For example, the `netbox-device` source record maps to three canonical entities and two
canonical edges:

```text
source-mapping/
  netbox-device/
    device/                        # condition: F5 hardware -> device (physical)
    load-balancer/                 # condition: NetBox role loadbalancer -> load-balancer (role)
    lb-guest/                      # condition: F5-TENANT -> lb-guest (tenant)
    device-hosts-load-balancer/    # edge: device HOSTS load-balancer
    load-balancer-hosts-lb-guest/  # edge: load-balancer HOSTS lb-guest
```

An entity mapping targets its canonical schema. An edge mapping targets the generic
`edge` schema and sets the `edgeType`. The physical `device` and the logical
`load-balancer` role are separate entities joined by an edge.

## descriptor.yaml

The descriptor conforms to the Source Mapping Descriptor Specification v0.1.0
([`../source-mapping-descriptor-v0.1.0.md`](../source-mapping-descriptor-v0.1.0.md)).

| Field | Required | Purpose |
| --- | --- | --- |
| `$schema` | yes | Absolute URI of the descriptor format schema. |
| `formatVersion` | yes | Descriptor format version; `0.1.0`. |
| `id` | yes | Source mapping logical type, for example `load-balancer`. |
| `sourceSchema.id` | yes | The source-record schema the mapping reads. |
| `engine.language` | yes | The program language, for example `ocg-dsl`. |
| `engine.languageVersion` | yes | The language version, for example `0.1.0`. |
| `engine.executionProfile` | yes | The execution profile, for example `ocg-custom-transformations`. |
| `programs.transformations` | yes | One or more transformation programs. |
| `programs.condition` | no | A condition program that decides when the mapping applies. |

A mapping's identity is the pair `(sourceSchema.id, id)`. The `id` is the target-scoped
short name, not a composite string. Tooling reads the two parts as discrete fields and
does not split a combined id.

Each transformation binding carries `targetSchema`, `cardinality` (`one` or `many`),
`programRef`, and `programDigest`. A condition binding carries only `programRef` and
`programDigest`.

### Schema references and the authoring form

A schema reference (`sourceSchema`, `targetSchema`) is an `id` plus at most one selector:
`revision` (an exact artifact revision) or `version` (a schema-release selector). These
are two distinct selectors; the spec requires exactly one when a selector is present.

Authored descriptors carry `id` only, with no selector. The revision or version is bound
at release time, because an author cannot know a release's revision or version before the
release exists.

### Program references

`programRef` is a manifest-local resource name, not a file path. By the authoring rule the
resource name equals the on-disk program filename within the mapping directory, so
`condition.ocgdsl` and `transformation.json` are both the filename and the resource name.
The release step records each program as a resource with role `program`. `programDigest`
is the SHA-256 of the exact program bytes, written as `sha-256:<hex>`; the validator
recomputes and compares it.

A transformation MUST target a canonical schema (entity or edge).
It MUST NOT target a source-record schema.

## ocg-dsl programs

An ocg-dsl program is a JSON document. A transformation program carries a `rules`
array. A condition program carries a single `condition` expression.

Each transformation rule carries a `target` and exactly one source form. The `target`
is an RFC 6901 JSON Pointer into the target record. The source form is one of:

| Form | Meaning |
| --- | --- |
| `value` | A literal value. |
| `from` | An RFC 9535 JSONPath into the source record. |
| `cel` | A CEL expression evaluated against the source record. |

A condition expression uses the same `value`, `from`, or `cel` form and yields a
boolean.

The first pass validates program structure only. Backlog #366 defines the allowed CEL
functions and transform built-ins. This repository does not execute programs.

## Many mappings per source

One source schema MAY have many source mappings. Each mapping carries its own
condition. The registry exposes all candidates. The runtime engine evaluates the
conditions and runs the transformations.
