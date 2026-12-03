# Documentation

Developer documentation for the Schema Authoring Environment, organized by what you need
(following the [Diátaxis](https://diataxis.fr) model).

## How-to guides

Task steps, for when you know what you want to do.

| Guide | Answers |
| --- | --- |
| [`authoring.md`](authoring.md) | How do I add or change an artifact? |
| [`releasing.md`](releasing.md) | How do I build, sign, and publish a release? |

## Reference

Field-level facts, for looking up.

| Reference | Describes |
| --- | --- |
| [`formats/`](formats/) | The structure and required fields of each artifact kind. |
| [`allowed-yaml.md`](allowed-yaml.md) | The YAML subset the converter accepts. |
| [`schema-release-manifest-v0.1.0.md`](schema-release-manifest-v0.1.0.md) | The Schema Release Manifest format (authoritative). |
| [`source-mapping-descriptor-v0.1.0.md`](source-mapping-descriptor-v0.1.0.md) | The Source Mapping Descriptor format (authoritative). |

## Explanation

Background, for understanding why.

| Document | Explains |
| --- | --- |
| [`architecture.md`](architecture.md) | The end-to-end flow, the revision model, and the release chain. |
| [`model-decisions.md`](model-decisions.md) | The modeling decisions behind the canonical artifacts. |
| [`open-questions/`](open-questions/) | Unresolved design questions, one `oq-<topic>.md` per topic. |
