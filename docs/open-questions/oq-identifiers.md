# OQ: Identifiers — the IRI / identity model

Open-questions tracker (`oq-`) for the canonical identity scheme. This records the
arguments, not a settled decision. Status: OPEN. Owner to resolve with the canonical-model
owners (Martin Zuber) and the Schema Registry spec.

## The question

How should a canonical artifact's `iri` be formed, and what identity does a source mapping
mint versus what the OCG resolves downstream?

## What exists today (in this repo)

Source mappings mint IRIs like:

```
urn:ocg:role/load-balancer/<id>       # load-balancer entity
urn:ocg:device/<device_type.slug>/<id> # device entity
urn:ocg:tenant/lb-guest/<id>          # lb-guest entity
```

Schema `iri` descriptions declare the format as `urn:ocg:{category}/{slug}/{natural-key}`.

## What the spec mandates (authoritative)

`content/.../schema-registry/canonical-telemetry-model/index.md` and adr-016 define:

```
urn:ocg:<domain>/<source_system>/<natural-key>
```

Examples (telemetry): `urn:ocg:metric/prometheus/cpu.usage:node-07:1728719100`,
`urn:ocg:log/opensearch/node-07.prod.internal:1728719100:prom-log-node07-abc123`.

`urn:ocg` is the "fixed URN namespace for the OCG canonical data model." The spec also
mandates (adr-016, schema-registry spec): internal twin identity is an opaque **UUID**
assigned by the Inventory Store; cross-source sameness is solved by **entity resolution**
using strong/medium/weak identifiers, as an explicit post-ingest OCG responsibility.

## Divergence found

1. Our middle segment is a `<slug>` (`load-balancer`, `f5-r5900`); the spec's is
   `<source_system>` (`netbox`). We dropped `source_system`.
2. Our `<natural-key>` is the source's autoincrement row `id`.

## First-principles stress test of the spec's assumptions

**A1 — an entity needs a structured, deterministic IRI at all.**
Against: mature systems use opaque surrogate keys (UUID) and keep source/type/key as
attributes; structured ids ossify into leaky contracts and can lie when the thing is
reclassified or the source renamed. For: the OCG ingests in a distributed pipeline where
determinism matters and there is no central allocator at the edge; a deterministic IRI
names an entity offline without a round-trip. Verdict: holds for the EDGE identifier, and
reveals there are two identifiers doing two jobs (edge IRI + resolved twin UUID).

**A2 — identity is source-scoped at ingestion (IRI encodes source_system).**
Against (the user's challenge): NetBox-42 and a ServiceNow reference to the same device
are born as different nodes; the model then bets entity resolution re-merges them, and
resolution is probabilistic, so imperfect resolution yields duplicate twins and erodes the
"one twin per entity" value. For: the source-agnostic alternative requires a shared stable
strong key both sources carry (e.g. serial), but not every record has one (demo: 39/48
VCMP have no serial), and if a universal key existed you would not need resolution at all.
Verdict: source-scoping is the honest admission that no universal cross-source key exists.
Holds — BUT the whole model's value rests on a downstream resolution layer we do not build.
State that dependency explicitly.

**A3 — convergence happens later via entity resolution into a UUID twin.**
This is where the user's "same device from NetBox and ServiceNow" concern is actually
answered: not by the IRIs matching (they stay distinct = provenance), but by resolution
matching on strong identifiers (serial, asset tag) linking both source IRIs to one twin
UUID. Minting the twin + resolution is downstream (Inventory Store), out of this repo.

**A4 — natural-key = the source's record id. (WEAKEST ASSUMPTION.)**
Against: NetBox `id: 42` is an autoincrement row id — the weakest identifier: unstable
across re-import, meaningless, never shared across sources. Using it breaks the "stable
canonical identifier" promise in the same breath it is made. A strong-identifier-first key
(serial -> asset_tag -> source id fallback) is stable and closer to what multiple sources
share (the demo's `iri_template` + `iri_fallback` did exactly this). For keeping the row
id: serials are not universal, so a fallback ladder is needed anyway. Verdict: "natural-key
= row id" is a demo simplification, not principled. The principled form is a documented
strong-id-first fallback ladder. THIS is the real mis-assumption, more than source_system.

**A5 — a source mapping mints the final IRI.**
Against: if convergence is downstream, the mapping's IRI is provisional ("NetBox's claim"),
so minting a canonical-looking IRI implies an authority the mapping lacks. For: the
telemetry spec uses the IRI as the store dedup key (`urn:ocg:log:opensearch:a1b2c3` is the
Unique Key column) — a per-source dedup job the mapping can correctly do. Verdict: holds,
but clarifies the edge IRI's role as a per-source dedup/provenance key, not the canonical
cross-source identity.

## Findings

1. The model's value depends on a downstream entity-resolution layer this repo does not
   build and must assume is adequate. State as an explicit dependency.
2. The genuinely weak assumption is the NATURAL KEY, not `source_system`. We key IRIs on
   NetBox's autoincrement id; the principled choice is a strong-id-first ladder
   (serial -> asset_tag -> source id).

## Sub-questions still open

- What is the `<domain>` vocabulary for inventory entities? Spec examples are telemetry
  (`metric`/`log`/`span`). We invented `role`/`device`/`tenant` — unconfirmed.
- Is `<source_system>` stable? What is "netbox" when there are three NetBox instances?
- Natural-key composition + fallback ladder: serial -> asset_tag -> source id? Define it.
- Is minting the edge IRI even the authoring environment's job, or should mappings emit
  raw source identifiers and let the OCG construct the IRI?
- Does the authoring environment's identity choice constrain whether resolution can work
  (i.e. is "resolution is downstream, not our problem" actually true)?

## Decisions (fill in as resolved)

- _none yet_

## Input from the ocg-demo-python `demo-schema` branch (reviewed 2026-11-21)

That branch has a more developed model. It is a DEMO with placeholder authorities
(`ao`/`sci` prefixes, base IRIs marked PLACEHOLDER), not the authoritative spec, but it
answers several sub-questions above. Treat as a strong reference to confirm with the
canonical-model owners, not as law.

What it establishes (and we should likely adopt):

- **IRI is NOT node identity.** `namespace.yaml` is explicit: the AO spec prescribes no
  base IRI/prefix and "deliberately chose UUID node identity over IRIs because URI/IRI
  identifiers depend on namespace governance that does not exist in isolated/air-gapped
  environments." IRIs are "for the optional RDF projection only — never node identity."
  → This resolves A1/A5: the `urn:ocg:...` IRI our mappings mint is a deterministic
  PROJECTION from invariant facts, not the entity's identity. Node identity is a resolved
  UUID (downstream).
- **Source keys are aliases, never identity** (`canonical.yaml` R3): "IRIs are minted
  deterministically from invariant facts. Source keys are aliases on the identity spine,
  never identity." → Resolves A4: natural-key is NOT the source row id; the id is an
  alias. Strong-id fallback ladders are explicit (`fallback_order: [serial, asset_tag]`,
  `endpoint_fallback_order: [endpoint_uuid, endpoint_position]`).
- **Never mint an IRI with a placeholder component**; if undeterminable, the entity is
  **alias-only** until resolved.
- **Topology is not identity**: placement (which chassis hosts a guest) lives on edges,
  not IRI components. → Matches our device-vs-role / HOSTS reasoning, as a hard rule.
- **Three-layer namespace** (`namespace.yaml`): core (`ao`, spec vocabulary, stable every
  deployment) / deployment (`sci`, swappable) / external (standards aligned via
  `aligns_to:`). Load-bearing rule: core MUST NOT reference deployment ("delete the
  deployment layer and every core rule still evaluates").

Verbatim — the `identifier_model` block
(`ocg-demo-python@demo-schema:schemas/canonical/canonical.yaml`):

```yaml
identifier_model:
  strength_values: [STRONG, WEAK]
  strong_identifiers:
    core: [asset_uuid, serial, system_id, endpoint_uuid]
    deployment: []            # deployment-specific asset keys are added by bindings
  iri:
    prefix: "urn:ocg:"
    # Each template is keyed on the smallest scope where the local key is unique.
    derivations:
      asset:             "urn:ocg:asset/{manufacturer}/serial-{serial}"
      rack:              "urn:ocg:dc/{site}/{name}"
      guest:             "urn:ocg:dc/{site}/{name}"
      endpoint_strong:   "urn:ocg:endpoint/{endpoint_uuid}"
      endpoint_position: "urn:ocg:endpoint/{region}/rd-{route_domain}/vip/{address}"
    endpoint_fallback_order: [endpoint_uuid, endpoint_position]
    fallback_order: [serial, asset_tag]
```

Verbatim — the namespace layers (`...@demo-schema:schemas/canonical/namespace.yaml`), and
its spec note: "the AO spec prescribes NO base IRI or prefix ... It deliberately chose UUID
node identity over IRIs because URI/IRI-based identifiers depend on namespace governance
that does not exist in isolated air-gapped environments. So `ao`/`sci` below are OUR
choice, and IRIs are for the optional RDF projection only — never node identity."

```yaml
namespace:
  core:        { prefix: ao,  base: "https://apeiro.dev/ns/ao#" }   # PLACEHOLDER authority
  deployment:  { prefix: sci, base: "https://sap.example/ns/sci#" } # swappable per deployment
  external:    { aas: "...", otel: "...", redfish: "...", openconfig: "..." }  # alignment targets
```

Note the demo's own IRI examples still key `asset` on `serial` and fall back to
`urn:ocg:nb/{id}` (netbox id) only when serial is blank — i.e. strong-id-first with a
source-id fallback, NOT source-id-first. Our mappings currently do the opposite.

## The confidence-gradient model (proposed 2026-11-21)

Key reframing from discussion: declarations and entity resolution are not two separate
PLACES — they are one SPECTRUM of identity evidence.

- The system OWNER knows their system. When they author a declaration — strong-identifier
  lists, a deterministic reference transform (e.g. the demo's `netbox_name_from_hostname`:
  log hostname → NetBox name, hand-verified count=1), a fallback ladder — that is
  HIGH-CONFIDENCE, owner-asserted identity evidence.
- When the owner does NOT declare, the system must FALL BACK to its own probabilistic
  resolution (strong/weak identifier matching, confidence thresholds).
- So an owner declaration is not a REPLACEMENT for resolution; it is the strongest INPUT
  to it. The demo already encodes this as precedence on edges (`asserted_by`: "devices'
  own pairing config > managing control plane's record > naming heuristic").

Boundary (proposed): data-schemas OWNS the declarations (strong-identifier model, IRI
derivation templates, fallback ladders, deterministic reference transforms) because that
is where the owner contributes governed knowledge. The PROBABILISTIC RESOLUTION ENGINE
(threshold/confidence matching, UUID minting, cross-source twin merge) runs in a
downstream runtime component and CONSUMES these declarations as its highest-confidence
signals. "Declare here (high confidence), resolve there (using declarations + fallback)."

Distinction that de-conflates the demo: a deterministic REFERENCE transform
(`transform(hostname) → name → entity`, verifiable, count=1) is authorable here — it is a
pure function like an ocg-dsl transformation. The probabilistic `resolution:` block
(ratios, `merge_confidence_threshold`) is NOT authorable execution; at most its POLICY
could be governed data, but the act of resolving is runtime.

See [[oq-provenance-confidence]] for the open mechanism: how a declaration marks its
confidence / `asserted_by` so the resolver can rank owner-asserted evidence above inferred
matches.

## Proposed boundary rule: authored transforms must be pure

The declaration-vs-resolution line is NOT which field or which kind. It is whether the
operation needs the entity POPULATION and can be AMBIGUOUS.

- An **authored declaration** (in data-schemas) MUST be a PURE function of a single record:
  `transform(identifier) → key`. No lookup against other entities; deterministic; one
  output. Examples: strip a domain, normalize a serial, a fixed `s3waf*`→FQDN rule.
- Anything that **matches an identifier against the set of known entities** (and so can
  return 0 / 1 / many) is RESOLUTION and belongs to the downstream resolver. Example:
  "strip the trailing `-NN` until the result uniquely matches one entity" — needs the
  population, can be ambiguous.

This keeps authored transforms verifiable offline (our determinism bar) and keeps the
stateful, probabilistic matching in one place. See the worked brittleness/generalization
analysis in [[oq-telemetry-bindings]].

## Open sub-questions added

- The `<domain>` vocabulary (telemetry uses metric/log/span; inventory uses asset/dc/...);
  confirm the full set from `canonical.yaml` derivations vs. our invented role/device/tenant.
- Do we adopt the three-layer namespace (core/deployment/external) in data-schemas?
- Do we author deterministic reference transforms here (tied to the bindings concept —
  see the bindings gap)?

## Spec authoring-env sweep findings (2026-11-21)

- **Spec URN grammar is `urn:ocg:{category}/{source_system}/{id}`**
  (`canonical-inventory-model/index.md` ~line 331). This CONFIRMS the OQ finding: our
  mappings dropped `{source_system}` and used a `{slug}`, so they are malformed against the
  spec grammar. Reconcile category tokens (we invented role/device/tenant) with the spec's
  category vocabulary.
- **Identifier strength: spec is THREE-TIER (STRONG/MEDIUM/WEAK)**
  (`canonical-inventory-model` ~498-504): Strong = serial/UUID/globalAssetId; Medium =
  system IDs, hostnames, MAC; Weak = IPs, dynamic names. The demo uses a BINARY STRONG/WEAK
  model. Our data-schemas has no strength model yet. The medium tier has distinct merge
  semantics ("if only medium identifiers... last-write-wins"), so binary loses information.
  OPEN: adopt three-tier.
- **BaseModel required fields** (`canonical-inventory-model` ~320-352): `iri`,
  `artifact_type`, `source_system`, `extensions` (+ optional `ingested_at`). EntityModel
  adds `name`, `source_id`, `created_at_source`, `last_updated_at_source`. Our canonical
  schemas roughly match but should be audited against this.
- **adr-016 location caveat**: the sweep could NOT find a standalone `adrs/adr-016`
  identity ADR under spec-ocg; the opaque-UUID decision is cited second-hand by the demo as
  "§OCG D15/D16". The canonical DATA MODEL adr-016 content is at
  `components/schema-registry/canonical-inventory-model/index.md`. VERIFY which document
  actually mandates UUID identity before citing "adr-016" as authority.

See also: [[oq-namespace-layering]] (identity rests on opaque UUID, air-gapped),
[[oq-schema-classes]], [[oq-release-manifest]].

## Spec change — PR #151 moves the IRI from URN to HTTPS URL (2026-12-02)

`autonomous-operations` PR #151 (OPEN, Zhidan Zheng, "the canonical inventory model")
revises `canonical-inventory-model/index.md`. It changes the entity/edge `iri` format.

- Prior form (recorded above, line ~242): `urn:ocg:{category}/{source_system}/{id}`.
- New form in PR #151: `https://operational-context-graph.dev/<domain>/<intrinsic-id>/<natural-key>`.
  - `<domain>` is derived from `artifact_type`: `hw`, `net`, `dc`, `org`, `ops`, `sec`, `app`.
  - `<intrinsic-id>` is the originating authority or intrinsic identity (manufacturer slug
    for physical assets; source system for logical/operational resources; canonical
    authority for organizational entities).
  - `<natural-key>` is a stable key, strong-id-first (`serial-{SERIAL}`, fallback
    `assettag-{TAG}`/`mac-{MAC}`), never mutable fields.
  - Example: `https://operational-context-graph.dev/hw/cisco/serial-FOC2347G12X`.

This confirms two earlier findings in this doc and conflicts with current repo output:

1. Strong-id-first natural keys (finding A4) are now the spec rule, not a demo nicety.
2. Our artifacts still emit `iri` as a URN: `urn:ocg:device/<slug>/<id>`
   (`artifacts/source-mapping/netbox-device/device/transformation.json:4`; schema `iri`
   description `artifacts/schema/canonical/device/schema.yaml:25`). This is the URN form,
   the autoincrement-id natural key, AND the invented `device`/`role`/`tenant` domain
   tokens — all three now diverge from PR #151.

This is the `iri` INSTANCE-identity space, not the JSON Schema `$id` space. PR #151 does
not mention `$id`; our `$id` placeholder (`https://schemas.ocg.example/`, `artifact.IDBase`)
is unaffected and remains a separate Medium item.

STATUS: noted, not acted on (user direction 2026-12-02). PR #151 is OPEN and may change;
re-stamping our `iri` output is deferred. Resolve with the canonical-model owners before
changing artifacts. Re-stamp touches both the schema `iri` descriptions and every source
mapping that mints an `iri`.

## References

- `content/Architecture/Specifications/spec-ocg/components/schema-registry/canonical-inventory-model/index.md` (URN grammar, BaseModel, strong/medium/weak)
- `content/Architecture/Specifications/spec-ocg/components/schema-registry/canonical-telemetry-model/index.md` (telemetry IRI templates)
- `content/Architecture/Specifications/spec-ocg/flows/entity-resolution/index.md` (matching/fusion; thresholds)
- Schema Registry component spec (UUID internal identity, versioning); adr-016 location to verify
- Demo `schemas/canonical/canonical.yaml` (`identifier_model`, `iri` derivations, fallback ladders)
