# OQ: Provenance and confidence of identity declarations

Open-questions tracker (`oq-`). Status: OPEN. Split out from [[oq-identifiers]].

## The question

When a system owner authors an identity declaration (a strong-identifier list, a
deterministic reference transform, a fallback ladder, an edge assertion), how does that
declaration carry its PROVENANCE and CONFIDENCE, so a downstream entity-resolution engine
can rank owner-asserted evidence above values it infers itself?

## Why this exists

From the confidence-gradient model in [[oq-identifiers]]: declarations and resolution are
one spectrum. An owner declaration is high-confidence identity evidence that FEEDS
resolution; absence of a declaration makes the system fall back to probabilistic matching.
For the resolver to use that gradient, each declaration needs a machine-readable marker of
"who asserted this and how strongly," otherwise the resolver cannot tell an owner-verified
link (e.g. `netbox_name_from_hostname`, verified count=1) from a guess.

## What the demo already has (reference, not law)

`ocg-demo-python` `demo-schema` encodes a precedence ladder on edges via `asserted_by`,
and the probabilistic thresholds in the canonical `resolution:` block.

Verbatim — edge `asserted_by`
(`...@demo-schema:schemas/canonical/canonical.yaml`, MEMBER_OF LBGuest→ResourceGroup):

```yaml
- edge_type: MEMBER_OF
  from: LBGuest
  to: ResourceGroup
  properties:
    role: { type: enum, values: [active, standby, member], required: true }
    asserted_by:
      { type: string, required: true,
        note: "Source asserting membership. Precedence: devices' own pairing config >
               managing control plane's record > naming heuristic. Disagreement between
               sources is a drift finding." }
```

Verbatim — the resolver thresholds
(`...@demo-schema:schemas/canonical/canonical.yaml`):

```yaml
resolution:
  weak_to_strong_ratio: 10
  strong_match_threshold: 0.8
  weak_match_threshold: 0.7
  merge_confidence_threshold: 0.8
```

And a telemetry binding's owner-asserted, verified identity transform
(`...@demo-schema:bindings/lb-telemetry.binding.yaml`, `device_logs`):

```yaml
- signal: device_logs
  entity_type: LBGuest
  store: octobus
  identity_field: log.syslog.hostname
  identity_from: { alias: netbox_name, transform: netbox_name_from_hostname }
  note: >
    Identity verified end-to-end against live NetBox 2026-10-01: every log hostname
    resolves to exactly one NetBox device (count=1). ... s3waf* keep full FQDN;
    everyone else strip to the first label.
```

So the demo has BOTH the owner-assertion precedence (declaration side) and the threshold
config (resolver side) — but does not clearly connect them into one confidence input.

## Sub-questions

- What is the vocabulary for a declaration's confidence/provenance? A precedence rank
  (owner-config > control-plane > heuristic)? A strength enum (STRONG/WEAK, as the
  identifier_model already uses)? A numeric score? Or just `asserted_by` + the resolver
  assigns the score?
- Where does this marker live: on the source mapping / reference transform, on the edge,
  on the identifier_model entry, or all three?
- Does data-schemas author the resolution POLICY (thresholds) at all, or only the
  declarations the policy consumes? (Leaning: declarations here, policy/engine downstream
  — see [[oq-identifiers]] boundary.)
- Fallback when no declaration exists: what minimum must the system do to resolve, and how
  is the lower confidence of an inferred link represented so consumers know it is weaker?
- Is "disagreement between sources is a drift finding" (demo) a resolver behavior, or
  something the authoring environment declares expectations for?

## Decisions (fill in as resolved)

- _none yet_

## References

- [[oq-identifiers]] — the confidence-gradient model this elaborates.
- `ocg-demo-python` `demo-schema`: `bindings/lb-telemetry.binding.yaml` (asserted_by,
  reference transforms), `schemas/canonical/canonical.yaml` (identifier_model, resolution).
- adr-016 (strong/medium/weak identifiers; entity resolution as an OCG responsibility).
