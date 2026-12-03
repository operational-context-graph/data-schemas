# OQ: Namespace layering and the open-core / multi-adopter model

Open-questions tracker (`oq-`). Status: OPEN. Related: [[oq-identifiers]].

## The question

The project is open source and serves MANY adopters. SCI (SAP Cloud Infrastructure) is one
adopter, and it is the lens we build through (NetBox, F5, Octobus). How should the schema
be layered so an adopter can borrow the generic high-level model and extend it for their
own environment, without the generic core absorbing SCI-specific assumptions?

## What the spec mandates (authoritative)

**Identity is an opaque internal UUID, NOT an IRI/URI — mandated (adr-006).** The ADR
"Twin-per-entity model with stable opaque internal identifiers" rejects IRI/URI by name:

> "It rejects Uniform Resource Identifier (URI) or Internationalized Resource Identifier
> (IRI) schemes because they depend on namespace governance that is absent in air-gapped
> environments."

It also rejects natural keys (hostname, serial — "reassignable") and composite keys ("tie
identity to one source and prevent multi-source resolution"). Grounded in the air-gapped
NFR (`ocg-nfr`: "The OCG MUST operate in air-gapped environments"). adr-006 also mandates
resolution at ingest WITH provenance: "The system must correct [an incorrect merge] by
appending a split operation with full provenance." → confirms [[oq-provenance-confidence]].

**Source mapping engine carries an `executionProfile`** (adr-018/adr-019) — an adopter
extension point for custom transform functions. Precedent that the spec anticipates
per-deployment extension in a bounded way.

## What the spec does NOT mandate

**There is NO namespace layering in the spec.** A search of spec-ocg and spec-ao for
adopter / deployment-layer / core-vocabulary / extension / namespace concepts finds
nothing; the schema-registry spec mentions "namespace" only incidentally. Naming is
deliberately IMPLEMENTATION-FREE (the whole reason adr-006 chose opaque UUIDs).

So the three-layer namespace is a DEMO invention — spec-CONSISTENT (it respects
implementation-free naming and air-gapped constraints) but UNRATIFIED. It is a legitimate
design contribution to propose, not a deviation, and the spec's deliberate openness is
what makes room for it.

## The demo's model (reference, not law)

`ocg-demo-python@demo-schema:schemas/canonical/namespace.yaml` header, verbatim:

```text
namespace.yaml — the ONLY file a new deployment edits to re-home the schema.
Three layers:
  core        — the Autonomous Operations SPEC vocabulary. Stable across every
                deployment. Named after the spec (ao), not the product, so any
                AO implementation shares it. DO NOT change per-deployment.
  deployment  — THIS deployment (SCI). Swappable: rename the prefix, delete the
                fields you don't have, add your own.
  external    — standards we align to via aligns_to: in schema.yaml.
```

```yaml
namespace:
  core:       { prefix: ao,  base: "https://apeiro.dev/ns/ao#" }   # PLACEHOLDER — needs a durable authority
  deployment: { prefix: sci, base: "https://sap.example/ns/sci#" } # SCI; another adopter deletes these, ao untouched
  external:   { aas: ..., otel: ..., redfish: ..., openconfig: ... } # alignment targets via aligns_to:
```

The load-bearing guard (verbatim from the namespace.yaml comment):

```text
LOAD-BEARING VALIDATOR RULE:
  No `layer: core` field or rule may reference a `layer: deployment` field.
  Test: delete the entire `deployment` layer and every core rule still evaluates.
```

Fields and entities carry `layer: core` or `layer: deployment`; edges and rules too. The
test IS the open-core boundary made executable. The rule is really implemented — in
`tools/validate_inventory.py` (line ~83, "THE LOAD-BEARING RULE: core must not reference
deployment"), though the namespace.yaml comment misnames the path as
`scripts/validate-schema.py`. Verified the enforcement exists; the cited path in the demo
is stale.

## The open-core / adopter-lens risk (first-class concern)

The project is generic and open source, but it is being built THROUGH the SCI lens
(NetBox inventory, F5/Octavia load balancers, Octobus logs). The risk: SCI-specific
assumptions leak into the generic `core` — so another adopter cannot borrow core without
inheriting SCI. The demo's layer-separation test is the mitigation: core MUST evaluate
with the entire deployment layer deleted.

Applied to OUR data-schemas, this is not yet enforced or even marked. Our current
artifacts were authored SCI-first with no core/deployment tag:
- `device`, `load-balancer`, `lb-guest`, `edge` schemas — which fields are generic (core)
  vs. SCI/NetBox-specific (deployment)? e.g. `device.manufacturer`/`model`/`serial` may be
  core, but a NetBox-specific status vocabulary or a capacity-pod tag would be deployment.
- `netbox-device` source schema + all `netbox-device/*` mappings are inherently deployment
  (NetBox is a source SCI uses), not core.

Flag: a later **core-vs-deployment audit** of our artifacts, once the layering model is
ratified — tag each field/artifact with a layer and run the "delete deployment, core still
evaluates" test against our own tree.

## Sub-questions

- Do we adopt the three-layer namespace in data-schemas, and author a `namespace.yaml`?
- Is the layer a property of each field (as the demo does: `layer: core|deployment`), of
  each artifact, or both?
- Where do the placeholder base IRIs resolve (`apeiro.dev/ns/ao#`, `sap.example/ns/sci#`
  are placeholders "needing a durable authority") — ties to the `$id`/vocab base URL
  pending task in `.claude/PLANS/pending-tasks.md`.
- Should the "delete deployment, core still evaluates" test become a CI check in our tooling?
- How does an adopter actually consume this: fork, overlay, or a declared extension
  mechanism? (The demo says "the ONLY file a new deployment edits" — one re-home point.)
- Is `core` named after the spec (`ao`) deliberately so it is product-neutral? Confirm the
  naming authority with the OCG owners.

## Decisions (fill in as resolved)

- _none yet_

## References

- adr-006 (opaque-UUID identity; rejects IRI/URI, natural, composite keys).
- `ocg-nfr` (air-gapped requirement grounding the identity choice).
- adr-018 / adr-019 (`executionProfile` as a bounded adopter extension point).
- `ocg-demo-python@demo-schema`: `schemas/canonical/namespace.yaml`,
  `tools/validate_inventory.py` (the layer-separation validator; namespace.yaml's comment
  misnames it `scripts/validate-schema.py`).
- [[oq-identifiers]], [[oq-provenance-confidence]].
