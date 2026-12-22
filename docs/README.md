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

The Schema Registry defines the authoritative Schema Release Manifest and Source Mapping
Descriptor formats (the `schema-artifacts` package and its JSON schemas). See the
[Schema Registry specifications](https://github.com/operational-context-graph/operational-context-graph/tree/main/services/schema-registry/docs/specifications)
and the [`schema-artifacts` package](https://github.com/operational-context-graph/operational-context-graph/tree/main/services/schema-registry/pkg/schema-artifacts).

## Explanation

Background, for understanding why.

| Document | Explains |
| --- | --- |
| [`architecture.md`](architecture.md) | The end-to-end flow, the code flow (where each check runs), the revision model, and the release chain. |
| [`model-decisions.md`](model-decisions.md) | The modeling decisions behind the canonical artifacts. |
| [`schema-artifacts-adoption-requests.md`](schema-artifacts-adoption-requests.md) | Changes requested of the Schema Registry's `schema-artifacts` package (authoring-time descriptor validation, producer-side serialization). |
