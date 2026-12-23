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

## Check your work locally

Run these from the repository root before opening a pull request.

Validate every artifact:

```sh
make validate
```

This checks schema and context payloads and context target references. It reports
`OK: all artifacts valid` or lists each failure. CI runs the same check on every pull
request. Source-mapping descriptors are validated at release time, not here.

Preview the generated JSON:

```sh
make generate
```

This writes the JSON derivation of your authored YAML into `gen/`: each schema and context
payload converted to JSON, and each source-mapping descriptor converted with its
`programDigest` injected from the program file bytes. The JSON is a pure function of the
authored YAML and matches what the release bundle ships. Use it to inspect the exact bytes
your YAML produces, including the injected digest.

## Do not commit generated JSON

`gen/` is gitignored and throwaway. Regenerate it with `make generate` at any time. Do not
commit it; the authored YAML is the single source of truth.

