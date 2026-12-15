# Schemas

This directory holds the JSON Schemas that validate the repository's own artifacts. These are committed artifacts of the
repository.

| File | Validates |
| --- | --- |
| `source-mapping-descriptor.schema.json` | Source mapping descriptor files. |
| `release-manifest.schema.json` | Release manifest files under `releases/`. |

The Source Mapping Language (SML) that defines program structure is owned by the Schema
Registry. This repository does not carry an SML program schema; program-body validation is
consumed from the Registry.

`source-mapping-descriptor.schema.json` and `release-manifest.schema.json` conform to the
authoritative v0.1.0 formats defined by the Schema Registry (the `schema-artifacts`
package and its JSON Schemas). The descriptor meta-schema validates the authoring form
(schema references carry `id` only; the release binds the revision/version selector). The
release-manifest meta-schema validates the released manifest structure; the generator that
emits a manifest (with JCS serialization and the change-summary diff) is a later phase.
