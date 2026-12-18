# Schemas

Artifact validation runs through the Schema Registry's `schema-artifacts` Go package, the
authoritative definition of the v0.1.0 formats. This directory holds no JSON Schemas.

| Validation | Owner |
| --- | --- |
| Schema and context payloads | `schema-artifacts` `artifact.ValidatePayloadFormat`, at authoring time (`validate`) and release time. |
| Source mapping descriptors | `schema-artifacts` `sourcemapping.ValidateRelease`, at release time. It requires the revision selectors a release binds, so authoring time does not validate descriptors. |
| Release manifest | `schema-artifacts` `manifest.Validate` and `artifact.Artifact.Validate`, at release time. |

The Source Mapping Language (SML) that defines program-body structure is owned by the
Schema Registry. This repository does not carry an SML program schema; program-body
validation is consumed from the Registry.
