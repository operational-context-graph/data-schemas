# Source mapping format

A source mapping maps a source record to a canonical record. It is one logical
artifact. It carries a descriptor, an optional condition program, and one or more
transformation programs. The programs version together with the descriptor.

This document is a usage guide with a worked example. The authoritative format is defined by
the [Schema Registry](https://github.com/operational-context-graph/operational-context-graph).
Where this guide and the Schema Registry differ, the Schema Registry governs.

## Files

A source mapping lives under `artifacts/source-mapping/<source>/<mapping>/`. Mappings
are grouped by their source schema. One source record produces several canonical
artifacts; each is its own mapping folder with its own condition.

| File | Purpose |
| --- | --- |
| `descriptor.yaml` | Identity, schema references, engine, and program bindings. |
| `transformation.json` | A transformation program. At least one is required. |
| `condition.cel` | An optional condition program. |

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

The descriptor format is defined and validated by the Schema Registry:
[Source Mapping Descriptor v0.1.0 specification](https://github.com/operational-context-graph/operational-context-graph/blob/main/services/schema-registry/docs/specifications/source-mapping-descriptor-v0.1.0.md)
and its
[JSON schema](https://github.com/operational-context-graph/operational-context-graph/blob/main/services/schema-registry/docs/specifications/source-mapping-descriptor-v0.1.0.json).
Read the specification for the authoritative field list and rules.

An authored descriptor for the `netbox-device` to `device` entity mapping:

```yaml
$schema: "https://operational-context-graph.dev/meta/source-mapping-descriptor"
formatVersion: "0.1.0"
id: device
sourceSchema:
  id: netbox-device
engine:
  language: ocg-sml
  languageVersion: "0.1.0"
  executionProfile: ocg-custom-transformations
programs:
  condition:
    programRef: condition.cel
  transformations:
    - targetSchema:
        id: device
      cardinality: one
      programRef: transformation.json
```

The rest of this section covers the conventions specific to this repository's authoring
form; for field definitions, see the Schema Registry.

A mapping's identity is the pair `(sourceSchema.id, id)`. The `id` is the target-scoped
short name, not a composite string. Tooling reads the two parts as discrete fields and
does not split a combined id.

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
`condition.cel` and `transformation.json` are both the filename and the resource name.
The release step records each program as a resource with role `program`. The release
derives each program's digest from the program bytes and binds it into the released
descriptor as `programDigest`, written as `sha-256:<hex>`. The author omits it.

A transformation MUST target a canonical schema (entity or edge).
It MUST NOT target a source-record schema.

## Programs

Program structure, the program languages, and the program media types are defined by the
Source Mapping Language specification in the Schema Registry:
[specification](https://github.com/operational-context-graph/operational-context-graph/blob/main/services/schema-registry/docs/specifications/source-mapping-language-v0.1.0.md)
and its
[JSON schema](https://github.com/operational-context-graph/operational-context-graph/blob/main/services/schema-registry/docs/specifications/source-mapping-language-v0.1.0.json).

This repository binds each program by reference and digest. It does not define or execute
the program language.

## Many mappings per source

One source schema MAY have many source mappings. Each mapping carries its own
condition. The registry exposes all candidates. The runtime engine evaluates the
conditions and runs the transformations.
