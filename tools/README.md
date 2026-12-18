# Schema authoring tool

The Go tool that converts, validates, and bundles schema artifacts. It lives in
`tools/`. The commands below run from the repository root through the top-level
`Makefile`. Run `make help` for the full list.

## Development commands

| Command | Does |
| --- | --- |
| `make build` | Compile the tool. |
| `make test` | Run unit tests. |
| `make vet` | Run `go vet`. |
| `make lint` | Run `golangci-lint` (the code-quality gate). |
| `make todo` | List `TODO`, `FIXME`, and `HACK` comments in the tool. |
| `make tidy` | Run `go mod tidy`. |
| `make tidy-check` | Fail when `go.mod` or `go.sum` are not tidy. |
| `make vuln` | Run `govulncheck`. |

## Listing open TODOs

`make todo` reports every `TODO`, `FIXME`, and `HACK` comment in the Go sources, so
deferred work is visible in one place. It uses `golangci-lint` with an isolated config
(`tools/.golangci.godox.yml`) that enables only the `godox` linter. `make lint` does not
enable `godox`, so the code-quality gate stays separate from TODO reporting and does not
fail on a tracked TODO.

Write a TODO as a plain comment: `// TODO(<slug>): <text>`.

## Pipeline commands

| Command | Does |
| --- | --- |
| `make validate` | Validate every artifact in `artifacts/`. |
| `make generate` | Write generated JSON into `gen/` (gitignored). |
| `make release VERSION=x.y.z` | Write the release input into `release/`. |
| `make bundle VERSION=x.y.z` | Write the OCM CTF bundle inputs and add the component version (needs `ocm`). |
| `make sign VERSION=x.y.z` | Sign the component version (needs `SIGN_KEY` and `ocm`). |
| `make verify VERSION=x.y.z` | Verify the component signature (needs `ocm`). |
| `make publish VERSION=x.y.z` | Push the signed CTF (needs `ocm`). |

For the end-to-end flow and where each check runs, see
[`docs/architecture.md`](../docs/architecture.md).
