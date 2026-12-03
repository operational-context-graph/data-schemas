# How to author a schema artifact

Task steps for adding or changing an artifact. For the field-level formats see
[formats/](formats/); for *why* identity and revisions work this way see
[architecture.md](architecture.md) and [model-decisions.md](model-decisions.md).

## Workflow

1. Create a folder for the artifact under `artifacts/<kind>/`.
2. Author the artifact in YAML. Follow [allowed-yaml.md](allowed-yaml.md).
3. For a schema, declare `x-schema-class` in the document. The tooling derives the rest of
   the artifact's identity from the document itself (see the format pages).
4. Open a pull request. CI validates every artifact on each pull request.

## Artifact kinds

| Kind | Folder | Format |
| --- | --- | --- |
| `schema` | `artifacts/schema/<canonical|source>/<type>/` | [schema.md](formats/schema.md) |
| `context` | `artifacts/context/<type>/` | [json-ld-context.md](formats/json-ld-context.md) |
| `source-mapping` | `artifacts/source-mapping/<id>/` | [source-mapping.md](formats/source-mapping.md) |

Edit one working file per artifact in place. Do not name or create revisions; the release
tooling mints them (see [architecture.md](architecture.md#revisions-and-the-release-chain)).

## After editing a program file

A source mapping binds each program by a `programDigest`. Recompute and update it:

```sh
shasum -a 256 transformation.json
```

Write the value in the descriptor as `sha-256:<hex>`. The validator recomputes the digest
and fails the check when it does not match.

## Do not commit generated JSON

The converter writes JSON to `gen/`, which Git ignores. Do not commit it.

