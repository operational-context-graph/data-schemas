# OQ: Telemetry bindings (signal → entity)

Open-questions tracker (`oq-`). Status: PARKED (2026-12-01). `telemetry-type` was dropped
from the maintained schema-class set (see [[oq-schema-classes]]); telemetry is deferred and
is not modeled as a schema class. This document is kept as the record of the research and
of how a telemetry signal would relate to an entity if telemetry is taken up later. The
spec findings below (from the OCG specs on `main`) remain valid; nothing here is built.
Surfaced reviewing the `ocg-demo-python` `demo-schema` branch.

## The question

data-schemas currently represents three artifact kinds: schema, context, source-mapping.
It has NO representation for the telemetry side — relating an observable SIGNAL (a metric,
a log stream, a span source) to the canonical ENTITY it is about. Should data-schemas
author "bindings," and what are they?

## Spec findings (2026-11-30) — read these first

Read from `Apeiro-autonomous-operations` on `main`: the Semantic Network Builder (SNB)
component + concept, ADR-006 (twin-per-entity, opaque internal id), ADR-007 (confidence-
scored layered resolution), ADR-016 (canonical data model, accepted), ADR-018 (source
mappings, accepted), and the canonical-telemetry-model (draft). They overturn the premise
this doc started from.

1. **Resolution is at BUILD time, in the SNB — not query time.** ADR-006 explicitly
   rejects query-time resolution ("traversal turns join-heavy and loses the O(depth)
   property RCA needs"). The SNB is the sole graph writer; its five-stage pipeline
   (schema mapping, ontology alignment, candidate matching, knowledge fusion, graph update)
   resolves observations into twins at ingest. So the demo's "resolution happens at query
   time" is NOT the accepted architecture.
2. **Telemetry has a canonical model, and an `EMITS` edge implies observation nodes — but
   "materialized as nodes" is an INFERENCE, not stated.** ADR-016 defines `TelemetryModel`
   (inherits `BaseModel`, so telemetry records have a canonical shape with `iri`). The
   concept doc defines an `EMITS` edge (Entity → Observation) and `MONITORS` (Collector →
   Entity); an edge endpoint must be a node, so Observation is presumably a node. BUT the
   node-type definition lists only devices/workloads/services (not observations), and no
   spec states that telemetry records materialize as graph nodes, nor at what granularity
   (every log line vs an aggregate). ADR-016 (rejected Option 4) even argues observations
   are "an observation of a resource, not a description of the resource itself" and warns
   against conflating entity identity with observations. So: canonical telemetry shape =
   yes; `EMITS`-to-observation-node = implied; per-record materialization = UNSTATED, open.
3. **The signal → entity link is a field, `source_object_id`,** on the telemetry record:
   "the native identifier of the entity this observation belongs to ... Null if
   unresolvable" (ADR-016 §1.2). It is a weak, source-native reference (hostname, resource
   name) that MAY be null. An `EMITS` edge (Entity → Observation) exists in the concept
   doc, but no spec states that the SNB builds it from `source_object_id`, or when — see
   gap 3.
4. **Source records map to entities AND edges AND identifiers** (ADR-018, accepted; ADR-016
   §5.1 NetBox example: 1 record → 2 entities + a RESIDES_IN edge). Source records are
   never stored as graph nodes; only canonical form is persisted.

## What this means for data-schemas

- A telemetry type is authored like an entity: a `telemetry-type` schema for the record
  shape (`log`, `metric`, `span`, ...), carrying `source_object_id` as the weak link to the
  emitting entity.
- A "binding" is most likely NOT a new artifact kind. The existing source-mapping machinery
  already maps a source record to a canonical record and can set `source_object_id` as a
  target field via the identity transform. A telemetry source-mapping targets a
  `telemetry-type` the same way an entity source-mapping targets an `entity-type`.
- The declaration-vs-resolution split holds, but at BUILD time: the identity transform
  (`transform(hostname) → key`) is the DECLARATION half we author; matching that key to
  exactly one entity, with confidence, is the SNB's RESOLUTION half (ADR-007). Telemetry
  identifiers (hostname, FQDN) are WEAK, so they do best-effort linking and do not drive
  merges.

## What the demo has (reference, not law)

`bindings/lb-telemetry.binding.yaml` maps signals to entity types. NOTE its "resolution
happens at query time" assumption is superseded by the specs above. Each binding carries:

- `signal` (e.g. `device_logs`, `l2_task_failures`, `as3_worker_queue_depth`)
- `entity_type` (e.g. `LBGuest`, `ResourceGroup`, `ServiceComponent`)
- `store` (prometheus / octobus / opensearch)
- a locator (`metric:` name, or `index_pattern:` + `select:`)
- an identity binding: `identity_label` / `identity_field` + `identity_from`
  `{ alias, transform }` — the deterministic reference transform that links the signal's
  identifier to the entity (e.g. `device_logs.identity_field: log.syslog.hostname` with
  `transform: netbox_name_from_hostname`).
- `timestamp_field`, `semconv_compliant`, notes.

The user's worked example: F5 device logs in Octobus key on `log.syslog.hostname`, which
arrives as an FQDN with extra labels; the transform strips to the first label (or keeps
the full FQDN for `s3waf*`) to match the bare NetBox guest name. Verified count=1.

Verbatim — a Prometheus metric binding and the Octobus log binding
(`ocg-demo-python@demo-schema:bindings/lb-telemetry.binding.yaml`):

```yaml
- signal: l2_task_failures
  entity_type: LBGuest
  store: prometheus
  metric: octavia_l2_failed_futures
  identity_label: device                # BIG-IP hostname
  identity_from: { alias: bigip_hostname, transform: fqdn_normalize }
  note: Evidence for MEMBER_OF.failover_ready (failover-readiness gap).

- signal: device_logs
  entity_type: LBGuest
  store: octobus
  index_pattern: "cca-apjp1-ocb:c0002_log-*"
  identity_field: log.syslog.hostname
  identity_from: { alias: netbox_name, transform: netbox_name_from_hostname }
  timestamp_field: "@timestamp"
  semconv_compliant: false
  # s3waf* keep full FQDN; everyone else strip to first label. Verified count=1 (2026-10-01).
```

And the source-side of that transform, from the mapping it pairs with
(`...@demo-schema:schemas/mappings/f5_elasticsearch.yaml`):

```yaml
hostname_field: "log.syslog.hostname"
hostname_tokens: ["-lb", "s3waf"]       # match if either appears in the first label
identity_transform: netbox_name_from_hostname
```

## Why it matters

- It is the telemetry-correlation half of the model we have not yet authored.
- It is where the deterministic reference transforms live (see [[oq-identifiers]] and
  [[oq-provenance-confidence]]) — the owner's high-confidence identity declarations for
  observability data.
- Telemetry types (metric/log/span/event/alert) are a schemaClass we reserved
  (`telemetry-type`) but have authored no artifacts for.

## Brittleness and generalization of the identity transform (2026-11-21)

The demo's `netbox_name_from_hostname` (`s3waf*` → full FQDN; all others → first label) is
**brittle**: it is fitted to observed data on one region (ap-jp-1) at one date
(verified 2026-10-01, "every host → count=1"). A new host-naming pattern, a new region, or
a changed NetBox storage convention breaks it SILENTLY — and because it was verified once,
nothing watches for the regression. It is region-hardcoded (`region: ap-jp-1`,
`cluster: cca-apjp1-ocb`) and assumes a structure NetBox does not guarantee.

But the PATTERN generalizes. The user's framing — "attach xxx to the end of a NetBox
device, strip the last numbers until it matches" — is **progressive / longest-prefix
matching**: relax the telemetry identifier in deterministic steps (exact → strip domain →
strip trailing `-NN`/`-mgmt`/instance suffix → longest prefix) and stop at the first step
that matches exactly one entity. This describes the SHAPE of the mismatch (entity names are
a normalization/prefix of telemetry hostnames) instead of enumerating cases, so it scales
across naming conventions far better than the hardcoded rule.

The catch: "strip until it uniquely matches ONE entity" must consult the set of all known
entities and can return 0 / 1 / many. That is **resolution, not a pure transform**. Per
ADR-007 that resolution is the SNB's, at build time:

| Approach | Needs entity set? | Ambiguous? | Confidence | Lives |
| --- | --- | --- | --- | --- |
| Owner exact rule (`s3waf*`→FQDN) | no | no | highest (verified) | authored declaration (ours) |
| Owner normalization (strip domain / `-NN`) | no | no | high | authored declaration (ours) |
| Progressive-prefix match | yes | possibly | medium (computed) | SNB resolver (fallback) |
| Fuzzy / weak-id match | yes | yes | low | SNB resolver |

So the generalized matcher is NOT a replacement for the owner's rule — it is the FALLBACK
tier the SNB applies when no exact rule is declared. Brittleness is a property of the
gradient: the owner's exact rule is high-confidence BECAUSE it is exact; the general
matcher is robust but lower-confidence because it infers. The confidence score must reflect
which tier produced the link (see [[oq-provenance-confidence]] and ADR-007's thresholds:
auto-merge ≥ 0.8, human review 0.7–0.8).

Key boundary clarification: the declaration-vs-resolution line is NOT about which field or
which kind. It is about whether the operation **needs the entity population and can be
ambiguous**. A pure `transform(identifier) → key` is a declaration (ours); `match
identifier against all entities` is resolution (the SNB's). See the boundary rule in
[[oq-identifiers]].

## Sub-questions

- Is a binding a new first-class artifact kind? LIKELY NO — a telemetry source-mapping to a
  `telemetry-type` that sets `source_object_id` reuses existing machinery. Confirm once a
  worked example is authored.
- How does a binding relate to a source-mapping? Same machinery: a source-mapping
  transforms a source record into a canonical record; a telemetry mapping does the same and
  sets the weak `source_object_id` link. No separate "binding" concept exists in the OCG
  specs.
- Declaration vs downstream: the identity transform (ours) is a declaration; the match to a
  single entity (SNB, build time) is resolution. The demo's "query time" framing is wrong.
- Does the identity transform reuse ocg-dsl? Open — likely yes (it is a
  `transform(field) → value` rule), to confirm when authoring the example.

## Decisions (filled in as resolved)

- 2026-11-30: Resolution is BUILD-time (SNB), not query-time. Corrects the demo premise.
- 2026-11-30: Telemetry has a canonical shape (`TelemetryModel`); the signal→entity link
  is the `source_object_id` field, which the SNB resolves. The concept doc's `EMITS`
  (Entity→Observation) edge implies observations are graph nodes, but per-record
  materialization and granularity are unstated — open (gap 3 below).
- 2026-11-30: A "binding" is provisionally a source-mapping targeting a `telemetry-type`,
  not a new artifact kind. Pending a worked example to confirm.

## Open items for the OCG team (spec gaps, not ours to settle)

1. **No "binding" concept in the OCG specs.** "Binding" there means schema↔JSON-LD-context
   only. A signal→entity binding has no reserved OCG term; `source_object_id`, `EMITS`, and
   `MONITORS` are the only hooks. Confirm the source-mapping-to-telemetry-type approach is
   acceptable.
2. **Identifier strength is contradicted across ACCEPTED specs.** ADR-007 + the
   semantic-network concept use binary STRONG/WEAK; ADR-016 uses three-tier
   Strong/Medium/Weak (MAC and asset-tag change tiers between them). Our `identifier-type`
   schema needs a strength classification; the authorities disagree. Reconcile before
   finalizing. See [[oq-identifiers]].
3. **Telemetry resolution point and `source_object_id` ownership are unstated.** No flow
   step describes telemetry entity resolution or `EMITS`-edge creation; `source_object_id`
   "may be null/unresolvable" with no stated resolver. Confirm the SNB resolves it at build
   time and who may leave it null.
4. **`telemetry-type` is absent from Martin's `schema-artifacts` validator** (accepts only
   entity/identifier/edge/source-record). Telemetry schemas will fail his
   `ValidatePayloadFormat` until reconciled — the same blocker as the package swap-in.
   Also: `iri` is required on telemetry records (ADR-016) while ADR-006 rejects IRI
   identity (reconcilable as projection-vs-identity, but unstated).

## References

- `ocg-demo-python` `demo-schema`: `bindings/lb-telemetry.binding.yaml`.
- OCG specs on `main`: `components/semantic-network-builder/index.md`,
  `concepts/semantic-network/index.md`, `adrs/adr-006`, `adrs/adr-007`, `adrs/adr-016`,
  `adrs/adr-018`, `components/schema-registry/canonical-telemetry-model/index.md`.
- [[oq-identifiers]], [[oq-provenance-confidence]].

