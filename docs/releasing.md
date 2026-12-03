# How to build and publish a release

Task-oriented steps for producing a schema release. For *why* the pieces work this way
(revisions, the ledger, the release chain, the provider/registry boundary), see
[architecture.md](architecture.md). For field-level formats, see the
[manifest](schema-release-manifest-v0.1.0.md) and
[descriptor](source-mapping-descriptor-v0.1.0.md) references.

## Build the provider release input

```sh
make release VERSION=0.1.0
```

This writes `release/release-input.json`, the provider-side input the importer consumes.
Override the Git source with `--repository` / `--commit` if the defaults (remote `origin`,
`HEAD`) are wrong. The `release/` directory is generated output; do not commit it.

## Build the OCM CTF bundle

```sh
make bundle VERSION=0.1.0
```

This writes, under `release/` (a build artifact, gitignored):

- `schema-release-manifest.json` — the JCS manifest bytes.
- `release-content/` — one file per manifest `bundlePath`.
- `component-constructor.yaml` — the OCM constructor (two resources: manifest `File/v1`,
  content `Dir/v1` TAR).

It also updates `releases/revisions.json`, the committed revision ledger. **Commit that
file** — it carries revisions forward to the next release.

`make bundle` then runs `ocm add component-version`. The component version equals
`VERSION`, which must equal the manifest `schemaVersion`.

## Sign, verify, and publish

```sh
make sign    VERSION=0.1.0 SIGN_KEY=<path-to-private-key>
make verify  VERSION=0.1.0
make publish VERSION=0.1.0
```

`sign` uses `jsonNormalisationV4alpha1` normalization. `publish` pushes the signed CTF to
GHCR and verifies the pushed copy. The task ends at the push; the Schema Registry importer
pulls from GHCR.

If the team has confirmed a component name or registry other than the defaults
(`operational-context-graph/ocg-schema-release`, `ghcr.io`), pass `COMPONENT=` and
`OCI_REGISTRY=`.

## Release in CI

Push a `vX.Y.Z` tag, or run the `schema-release.yml` workflow manually. CI runs the full
`validate -> bundle -> sign -> verify -> publish` flow. It reads the signing key from the
`OCM_SIGN_KEY` secret and pushes with `GITHUB_TOKEN`.

## Requirements

- `ocm` must be on `PATH` for `bundle`, `sign`, `verify`, and `publish` (not for
  `release`). It is not installed in local dev by default; CI provides it.
- `VERSION` must be `MAJOR.MINOR.PATCH` with no leading zeros.
