# OQ: Schema class set

Open-questions tracker (`oq-`). Status: RESOLVED 2026-12-01 — `telemetry-type` dropped;
maintained set is `entity-type / edge-type / source-record`, `identifier-type` deferred.

## RESOLUTION (2026-12-01, supersedes 2026-11-21)

The maintained schema-class set is **`entity-type`, `edge-type`, `source-record`**.
`telemetry-type` is DROPPED; `identifier-type` stays deferred (not used yet).

Why: the Finding below established telemetry is not a spec schema class — the spec models
telemetry as `artifact_type` values (`metric`/`log`/`span`) inside the canonical model, not
as its own class. Dropping `telemetry-type` also keeps our set within Martin's
`schema-artifacts` validator (which accepts entity/identifier/edge/source-record and would
reject telemetry-type — confirmed by the 2026-11-30 spike), unblocking the package swap-in.
Telemetry as a whole is deferred; the parked analysis of how a telemetry signal would relate
to an entity lives in [[oq-telemetry-bindings]].

Net divergence from the spec's four (entity/identifier/edge/source-record): we defer
`identifier-type` and keep `source-record`. His validator accepts all three we emit, so this
is not a blocker. Re-evaluate `identifier-type` when entity resolution needs it present at
authoring time.

The 2026-11-21 note (which accepted telemetry-type) is superseded. The Finding below is
retained as the rationale and the record of how we relate to the spec.

## The question

What is the authoritative set of schema classes, and does ours match the spec?

## Finding

The spec does NOT enumerate a closed set of schema classes. Its vocabulary:

- **Artifact KINDS — a closed set of 3** (schema-registry index.md ~59-63; adr-015):
  `schema`, `context`, `source-mapping`. (We match this.)
- **schemaClass** — appears ONLY as an example token (`"schemaClass": "entity-type"`) in
  adr-015; never an enumerated list.
- The spec's recurring TYPE-FAMILY phrasing (adr-018 ~17-18; schema-registry ~17-18),
  verbatim: "every entity type, identifier type, edge type, and source mapping."

So the spec's recurring split is **entity-type / identifier-type / edge-type** (+ the
separate kind `source-mapping`). Only `entity-type` is shown as an actual schemaClass
token; `edge-type` is strongly implied.

## Divergence from ours

Our set: `entity-type / edge-type / telemetry-type / source-record`, with `identifier-type`
deferred.

- `entity-type`, `edge-type` — spec-backed. OK.
- `telemetry-type` — NOT a spec class. The spec models telemetry as `artifact_type` values
  (`metric`/`log`/`span`) inside the canonical model (canonical-telemetry-model), under
  kind `schema`, not as its own class. Our MEMORY already flagged we ADDED this.
- `source-record` — NOT a spec class. A source record is described by a source JSON schema
  (kind `schema`); the spec does not name a `source-record` class.
- `identifier-type` — a SPEC term we DROPPED (deferred). This is the concerning one:
  identity and entity resolution (adr-016 / canonical-inventory-model) lean on identifier
  types. Deferring a spec-named, identity-central class may be unsafe.

## Open points

- Realign class tokens to the spec's `entity-type / identifier-type / edge-type`?
- Is `telemetry-type` a legitimate local addition (telemetry has a distinct base model —
  TelemetryModel — so arguably yes) or should telemetry be `artifact_type` under a
  schema, per the spec? (This interacts with the inventory-vs-telemetry base-model split.)
- Is `source-record` needed as a class, or is "kind schema + no canonical class" enough to
  mark a source-record schema? (We currently use it in x-schema-class and buildKnown.)
- Un-defer `identifier-type`? What does an identifier-type schema look like, and does
  resolution need it present at authoring time?
- The manifest's per-artifact `schemaClass` field (Phase 4) depends on this set — so
  resolve before finalizing the manifest meta-schema.

## References

- `spec-ocg/components/schema-registry/index.md` (artifact kinds; "entity type,
  identifier type, edge type, and source mapping").
- `spec-ocg/adrs/adr-018/index.md` (~17-18, same four-way phrasing).
- `spec-ocg/adrs/adr-015/index.md` (`schemaClass: entity-type` example token).
- `spec-ocg/components/schema-registry/canonical-telemetry-model/index.md` (telemetry as
  artifact_type, not a class).
- Our `tools/pkg/artifact/artifact.go` `validClasses`, `x-schema-class`.
