# First-pass implementation plan — Schema Authoring Environment

Status: planning. This document is the resume point for building the end-to-end
first pass in the `data-schemas` repository. It is pseudocode and sequencing, not
final code. Read it top to bottom in a fresh session and execute phase by phase.

## Goal

One thin vertical slice that exercises all three tickets (#419 structure and formats,
then #420 manifest and changelog, then #421 validation CI) plus the #232 OCM bundling,
using a small seed example. "First pass, end to end, not final."

## Quality bar (non-negotiable)

First pass means **small scope, not low quality**. The slice is narrow (one small
example artifact set), but everything in it must be real and correct:

- Every piece is production-shaped: real converter, real validation, real manifest,
  real signed OCM bundle pushed to GHCR. No fake steps, no "we'll make it work later"
  placeholders in the pipeline itself.
- The only deliberate stand-ins are: (1) our own Go validation/manifest code in place
  of Martin's `schema-artifacts` package until it lands on `main` — but it must do the
  real checks, behind interfaces so the package swaps in cleanly; (2) the example set
  is small; (3) placeholder IRIs in the JSON-LD context are allowed, but the context
  must still be a valid JSON-LD document.
- Determinism, digest integrity, JCS canonicalization, disallowed-feature rejection,
  and signing are all real from day one — these are correctness properties, not
  polish, and must not be deferred.
- CI must actually fail on a bad artifact. Prove it with a deliberately invalid
  fixture before calling the pass done.

If a step cannot be done properly in the first pass, note it as an explicit open item
(below) rather than shipping a weak version of it.

## Ground rules (decided, do not re-litigate)

- Tooling language: **Go**. Libraries (ADR AO-008): YAML `go.yaml.in/yaml/v3`,
  JSON Schema `github.com/santhosh-tekuri/jsonschema/v6`, JSON-LD
  `github.com/piprate/json-gold`.
- Author in YAML; convert to JSON deterministically; generated JSON goes to `gen/`
  (gitignored), never committed.
- One working file per logical artifact; no revision token in filenames; revisions
  minted at release; `releases/<version>/release-manifest.json` is the selection.
- Per-artifact `artifact.yaml` carries identity (`kind`, `artifactType`) and, for a
  schema, `schemaClass`. A source mapping uses its `descriptor.yaml` as metadata.
- Tooling reads identity and class from the metadata files, NOT from folder names.
- Schema classes: `entity-type`, `edge-type`, `source-record`. `identifier-type` deferred.
  (`telemetry-type` was dropped 2026-12-01.)
  `identifier-type` deferred. (Diverges from the SDD's four — reconcile with Martin.)
- Martin's `schema-artifacts` Go package (manifest parse/canonicalize/validate/diff,
  digest verify) is NOT on `main` yet. First pass STUBS its role with our own minimal
  Go; swap the package in later. Do not block on it.
- Seed source: `ocg-demo-python` branch `canonical-schema` — pydantic `models.py`
  (BaseModel/EntityModel/TelemetryModel/Log/Edge) and `schemas/mappings/netbox_canonical.yaml`.
  Use as a conceptual seed, keep it SMALL, do not copy wholesale. The mapping there
  uses a demo-specific dialect (`when`/`produces`/`iri_template`), NOT our ocg-dsl —
  re-author, do not copy.
- Build in the local clone `~/IdeaProjects/data-schemas`, branch
  `feat/schema-authoring-environment`, local only, no push until reviewed.

## Already done this session (partial)

- Directory layout created: `artifacts/schema/canonical/network-device/`,
  `artifacts/schema/source/netbox-device/`, `artifacts/context/network-device/`,
  `artifacts/source-mapping/netbox-network-device/`, `gen/` (gitignored).
- Seed canonical schema authored: `artifacts/schema/canonical/network-device/schema.yaml`
  (NetworkDevice entity, from BaseModel + EntityModel). NOTHING committed.
- The old flat `artifacts/schema/.gitkeep` was deleted (staged as a deletion).

Verify this state first in the new session (`git status`), it may have changed.

## Target repository layout (first pass)

```text
artifacts/
  schema/
    canonical/
      device/                  # entity-type, physical racked unit (manufacturer, model, serial, rack, site)
      load-balancer/           # entity-type, the ROLE (renamed from network-device; that is a family, not a node)
      lb-guest/                # entity-type, tenant guest
      edge/                    # edge-type, GENERIC: artifactType const edge, edgeType enum (10 values incl ASSIGNED)
    source/
      netbox-device/           # source-record, the NetBox DCIM device record
  context/
    load-balancer/             # kind=context, artifactType=load-balancer (JSON-LD, placeholder IRIs)
  source-mapping/
    netbox-device/             # grouped by SOURCE; one record produces many artifacts
      device/                  # -> device (condition: manufacturer F5)
      load-balancer/           # -> load-balancer (condition: role.slug loadbalancer)
      lb-guest/                # -> lb-guest (condition: device_type.model F5-TENANT)
      device-hosts-load-balancer/    # -> edge, HOSTS (device hosts its load-balancer role)
      load-balancer-hosts-lb-guest/  # -> edge, HOSTS (load-balancer hosts tenant guest)
releases/
  1.0.0/
    release-manifest.json    # TODO: produced by the generator (Phase 4)
schemas/                     # JSON Schemas that validate OUR artifacts
  source-mapping-descriptor.schema.json  # TODO
  ocg-dsl.schema.json                    # TODO (structural; cel/transform set coordinated with #366)
  release-manifest.schema.json           # TODO (first-pass; align with SDD when it lands)
tools/ (or cmd/)             # Go tooling module
  go.mod
  ...                        # converter + validator + manifest generator
.github/workflows/
  schema-validation.yml      # TODO (#421)
docs/
  formats/{schema,json-ld-context,source-mapping}.md  # TODO
  authoring.md
  releasing.md
gen/                         # generated JSON, gitignored
```

## Phase 1 — finish the seed artifact set (#419)

Keep it minimal. For the first pass, author:

1. `artifacts/schema/canonical/network-device/artifact.yaml`:

   ```yaml
   kind: schema
   artifactType: network-device
   schemaClass: entity-type
   ```

2. `artifacts/schema/source/netbox-device/schema.yaml` — a small source-record schema
   describing the NetBox device record shape (id, name, device_type.model, serial,
   status, site.slug, created, last_updated). `additionalProperties: true` is fine.
   `artifact.yaml`: `kind=schema, artifactType=netbox-device, schemaClass=source-record`.
3. `artifacts/context/network-device/context.yaml` — a small JSON-LD context mapping a
   couple of canonical properties to IRIs (for example `name` -> schema.org/name).
   Placeholder IRIs are acceptable for the first pass. `artifact.yaml`:
   `kind=context, artifactType=network-device`.
4. `artifacts/source-mapping/netbox-network-device/`:
   - `descriptor.yaml`: `id=netbox-network-device`, `sourceSchema={id: netbox-device}`,
     `engine={language: ocg-dsl, languageVersion: 1.0.0, executionProfile: default}`,
     `programs.transformations=[{targetSchema:{id:network-device}, programRef:transformation.json, programDigest: <sha-256 of bytes>}]`,
     optionally `programs.condition={programRef:condition.ocgdsl, programDigest:...}`.
   - `transformation.json`: ocg-dsl rules, re-authored from netbox_canonical.yaml intent,
     for example `{"target":"/name","from":"$.name"}`, `{"target":"/artifactType","value":"network-device"}`.
   - Reminder: the demo mapping dialect is NOT ocg-dsl; translate the intent.

5. Author the three validating JSON Schemas under `schemas/` (descriptor, ocg-dsl,
   release-manifest). Keep the ocg-dsl schema structural only.

6. Document formats in `docs/formats/` and how-to in `docs/authoring.md` (brief).
   Already written: `docs/allowed-yaml.md` (the YAML allow/deny set the converter
   enforces) and `docs/architecture.md` (Mermaid end-to-end flow). Keep the converter's
   feature checks in sync with `docs/allowed-yaml.md`.

## Phase 2 — Go tooling module (converter + validator) (#419 formats + #421 checks)

> STATUS: DONE (2026-11-18). Built in `tools/` (module
> `github.com/operational-context-graph/data-schemas/tools`, go 1.26.1). Packages:
> `digest`, `yamlfeatures` (two-pass YAML allow-list), `convert`, `artifact` (discovery),
> `validate` (interfaces + santhosh-tekuri schema, json-gold context, descriptor +
> programDigest + ocg-dsl). CLI subcommands `convert` and `validate`. Tests pass incl.
> bad-fixture rejection and tamper detection; lint clean. Root `Makefile`, `.golangci.yml`,
> `go.work`. Deps pinned; `x/text` bumped to v0.44.0. CI split into two workflows below.

Create a Go module (name: decide; e.g. `github.com/operational-context-graph/data-schemas/tools`).
Pin `go.yaml.in/yaml/v3`, `santhosh-tekuri/jsonschema/v6`, `piprate/json-gold`.
Pin `golang.org/x/text` past the fixed version and plan a vuln scan in CI (AO-008).

### Converter (YAML -> JSON into gen/), pseudocode

The YAML allowed/disallowed feature set is its OWN validation stage, separate from
JSON Schema validation. It runs FIRST, on the YAML node tree, before conversion —
because once the YAML is JSON, anchors are already expanded and tags are gone, so a
later JSON-level check cannot see them. Two sub-passes:

  Pass 1 (node tree, pre-decode): reject disallowed STRUCTURAL features.
  Pass 2 (decoded value): reject disallowed VALUE forms (inf/nan, extreme exponents),
          which no library rejects for us — this needs explicit code.

Authoritative feature set: docs/allowed-yaml.md (and the design doc's "Authored YAML
constraints"). Keep the checks in sync with that list.

```text
func checkYAMLFeatures(raw) error:            # the allowed/disallowed set — Pass 1
    node = goyaml.ParseNode(raw)
    walk(node):
        reject if node.Anchor != ""           # anchors
        reject if node.Kind == AliasNode       # aliases
        reject if node.Tag == "!!merge"        # merge keys
        reject if explicit/custom tag          # TaggedStyle set, or tag not in core set
        reject if mapping key tag != "!!str"   # non-string keys (covers int/bool/seq)
    # each rejection carries line/column for an actionable CI message

func convert(srcPath) (jsonBytes, error):
    raw = readFile(srcPath)
    checkYAMLFeatures(raw)                      # Pass 1 — fail here on a disallowed feature
    var v any = goyaml.Unmarshal(raw)
    v = normalizeMaps(v)                        # map[any]any -> map[string]any
    walkValues(v):                              # Pass 2 — value-level number rules
        reject if float is +Inf / -Inf / NaN    # not valid JSON (else json.Marshal errors late)
        reject if float came from an extreme exponent (overflow/underflow)
    return json.Marshal(v)                      # encoding/json sorts keys -> deterministic
```

Write unit tests for both passes using fixtures: one artifact per disallowed feature
that MUST be rejected with a positioned message, plus a clean artifact that passes.
This is part of the "CI must actually fail on a bad artifact" quality bar.

### Validator, pseudocode

```text
func validateArtifact(dir):
    meta = readYAML(dir/artifact.yaml)        # kind, artifactType, schemaClass
    switch meta.kind:
      case schema:
         j = convert(dir/schema.yaml)
         assert valid JSON Schema Draft 2020-12 (santhosh-tekuri compile)
         assert $id present; $ref/$id resolve (offline, no network)
      case context:
         j = convert(dir/context.yaml)
         assert valid JSON-LD context (piprate/json-gold: parse @context)
    # for source-mapping dir (descriptor.yaml, no artifact.yaml):
      descriptor:
         d = convert(descriptor.yaml); validate against schemas/source-mapping-descriptor.schema.json
         for each program in d.programs:
            assert programDigest == sha256(programBytes)
            if engine.language==ocg-dsl: validate program against schemas/ocg-dsl.schema.json
            assert target JSON Pointers well-formed
         assert sourceSchema and each targetSchema resolve to known artifacts
```

Expose as CLI subcommands: `convert`, `validate` (and later `manifest`, `bundle`).
Run everything via one entrypoint so local authoring and CI call the same binary.

### Note on Martin's package (swap-in point)

Where this pseudocode says "validate JSON Schema / context / descriptor / digest",
that is exactly what `schema-artifacts` provides (`artifact.ValidatePayloadFormat`,
`sourcemapping.Validate`, `manifest.*`). Structure the Go so these are behind small
interfaces; when the package lands on `main`, replace the stub implementations with
calls into it. Do NOT duplicate its manifest logic long-term.

## Phase 3 — validation CI (#421)

`.github/workflows/schema-validation.yml`:

```text
on: [pull_request]
job:
  - checkout
  - setup-go (version from the tooling go.mod)
  - run: go run ./tools validate ./artifacts   # convert + validate every artifact
  - run: vuln scan (govulncheck or osv-scanner) to catch stale x/text
  fail the check on any non-zero exit; message names artifact + location
```

Pin all action SHAs (match existing workflows' style). REUSE is repo-wide via REUSE.toml.

## Phase 4 — release manifest (#420), first-pass stub

> STATUS: DONE (2026-11-21) as the PROVIDER-side release input, not the full registry
> manifest. `tools/internal/release` + `make release VERSION=x.y.z` emit
> `release/release-input.json` with provider-owned fields only (artifacts + payload
> digests + resources + dependencies + source + schemaVersion). Registry-owned fields
> (artifactRevision/canonicalUri/createdUnderSchemaVersion) are NOT emitted — the registry
> mints them, confirmed by Martin's schema-artifacts package (PR #182). The v1.0.0
> meta-schemas (`schemas/*.schema.json`) match Martin's specs. See
> `.claude/PLANS/phase-4-release-input.md` and `docs/releasing.md`. Deferred: JCS manifest
> generation, change-diff, storageCatalog/uriCatalog/bindings, and the swap to Martin's
> package when it lands on main.

```text
func buildManifest(version, artifactsDir, prevManifest?) manifest:
    for each artifact (walk artifact.yaml + descriptors):
        kind, artifactType, schemaClass = from metadata (NOT folder names)
        bytes = convert(...)                      # the shipped JSON
        payload = { mediaType, sha256(bytes), size, bundlePath }
        artifactRevision = mint(bytes)            # content digest or ULID (Q10, defer)
        dependencies = derive from $ref / sourceSchema / targetSchema
    assemble: schemaVersion, previousRelease, source{repo,commit from git},
              artifacts[], schemaContextBindings[], uriCatalog[], storageCatalog[],
              changes{} (diff vs prev; summary authored)
    serialize with JCS (RFC 8785): sorted, no BOM, no trailing newline, reject dup keys
    MUST NOT include the manifest's own digest
    validate against schemas/release-manifest.schema.json
```

First pass may hand-fill storageCatalog / schemaContextBindings (Q19 defers placement).
Swap to Martin's `manifest.*` + `manifest.Diff` when available.

## Phase 5 — OCM bundle -> GHCR (#232 DoD)

Reference: Release Importer SDD section "Common Transport Format (CTF) archive for a
schema release" (branch sdd/schema-registry), and the aos-demo repo for Makefile/sign.

```text
make bundle:
    write release-manifest.json (JCS bytes) to build dir
    assemble release-content/ (the artifact JSON files, bundlePath layout)
    component-constructor.yaml:
       one component version == schemaVersion
       resource schema-release-manifest: File/v1, mediaType application/vnd.apeiro.ocg.schema-release-manifest.v1+json
       resource schema-release-content:  Dir/v1, application/x-tar, compress:false reproducible:true preserveDir:false
    ocm add component-version --constructor ... --repository ctf::./out
    sign the component (jsonNormalisationV4alpha1), key per trust policy
    push CTF to GHCR with the agreed label   # TASK ENDS HERE
```

The importer pulls from GHCR — out of scope.

## Open items to confirm as you go

- Q10 revision token form (digest vs ULID) — #420.
- Q19 storageCatalog / schemaContextBindings placement — #420.
- Schema-class divergence RESOLVED 2026-12-01 (telemetry-type dropped; set is
  entity/edge/source-record, identifier-type deferred) — see docs/open-questions/oq-schema-classes.md
- How to consume `schema-artifacts` externally (it is a package inside the
  schema-registry service module, not a standalone module) — ask Martin at PR time.
- GHCR label/naming for the published bundle — confirm with the team.

## First actions in the new session

> SUPERSEDED (2026-11-21). Phases 1-4 and Phase 5 part 1 are DONE. The current entry point
> is `.claude/sessions/2026-11-21-handoff.md` — read that first. Next work is Phase 5 part 2
> (OCM CTF bundle + GHCR); see `.claude/PLANS/phase-5-ocm-bundle.md`.

Historical (Phase-1-era) first actions:
1. `cd ~/IdeaProjects/data-schemas`; `git status`; confirm the Phase-1 partial state.
2. Finish Phase 1 seed artifacts (artifact.yaml files, source schema, context, mapping).
3. Then Phase 2 Go tooling. Keep Martin's-package calls behind interfaces.
