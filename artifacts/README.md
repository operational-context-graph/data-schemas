# Artifacts

This directory holds the authored schema artifacts of the Operational Context Graph (OCG) data schema.

There are three artifact kinds. Each kind has its own subdirectory.

| Directory | Kind | Purpose |
| --- | --- | --- |
| `schema/` | `schema` | JSON Schema documents for canonical types and source record structures. |
| `context/` | `context` | JSON-LD context documents that map properties to external vocabularies. |
| `source-mapping/` | `source-mapping` | Descriptors and transformation programs that map source records to canonical records. |

## Layout

An artifact lives under `<kind>/<logical-type>/`. The `<logical-type>` is the logical artifact type. It matches
`[a-z0-9]+(?:-[a-z0-9]+)*`.

An author edits one working file per artifact in place. An author does not create or name revisions. The release tooling
mints a revision from the final bytes when it builds a release. Revisions are recorded in release manifests under
`releases/`, not in authored filenames.

## Reference

Each artifact kind's structure and required fields are documented in
[`../docs/formats/`](../docs/formats/). The Schema Registry defines the authoritative
Schema Release Manifest and Source Mapping Descriptor formats through its
`schema-artifacts` package; artifact validation runs through that package.

The authoritative format specifications and their JSON schemas live in the Schema Registry:

- Schema Release Manifest v0.1.0 —
  [specification](https://github.com/operational-context-graph/operational-context-graph/blob/main/services/schema-registry/docs/specifications/schema-release-manifest-v0.1.0.md),
  [JSON schema](https://github.com/operational-context-graph/operational-context-graph/blob/main/services/schema-registry/docs/specifications/schema-release-manifest-v0.1.0.json)
- Source Mapping Descriptor v0.1.0 —
  [specification](https://github.com/operational-context-graph/operational-context-graph/blob/main/services/schema-registry/docs/specifications/source-mapping-descriptor-v0.1.0.md),
  [JSON schema](https://github.com/operational-context-graph/operational-context-graph/blob/main/services/schema-registry/docs/specifications/source-mapping-descriptor-v0.1.0.json)
- Source Mapping Language v0.1.0 —
  [specification](https://github.com/operational-context-graph/operational-context-graph/blob/main/services/schema-registry/docs/specifications/source-mapping-language-v0.1.0.md),
  [JSON schema](https://github.com/operational-context-graph/operational-context-graph/blob/main/services/schema-registry/docs/specifications/source-mapping-language-v0.1.0.json)
