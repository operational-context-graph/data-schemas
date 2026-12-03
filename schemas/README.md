# Schemas

This directory holds the JSON Schemas that validate the repository's own artifacts. These are committed artifacts of the
repository.

| File | Validates |
| --- | --- |
| `source-mapping-descriptor.schema.json` | Source mapping descriptor files. |
| `ocg-dsl.schema.json` | `ocg-dsl` transformation and condition program files. |
| `release-manifest.schema.json` | Release manifest files under `releases/`. |

The `ocg-dsl` schema defines the structure of a program. The set of allowed CEL
functions and transform built-ins is defined separately in backlog #366 and is kept in
sync with the schema.

`source-mapping-descriptor.schema.json` and `release-manifest.schema.json` conform to
Martin Zuber's authoritative v0.1.0 formats:
[`../docs/source-mapping-descriptor-v0.1.0.md`](../docs/source-mapping-descriptor-v0.1.0.md)
and
[`../docs/schema-release-manifest-v0.1.0.md`](../docs/schema-release-manifest-v0.1.0.md).
The descriptor meta-schema validates the authoring form (schema references carry `id`
only; the release binds the revision/version selector). The release-manifest meta-schema
validates the released manifest structure; the generator that emits a manifest (with JCS
serialization and the change-summary diff) is a later phase.
