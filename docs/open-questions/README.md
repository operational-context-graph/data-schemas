# Open questions

This directory tracks unresolved design questions. Each file is one topic, named
`oq-<topic>.md`.

An open-questions file records the arguments and trade-offs for a question that is not yet
settled, so the reasoning is not lost and can be resolved deliberately. Each file carries a
status, the competing arguments (argued from first principles where useful), the findings,
the still-open sub-questions, and a decisions section filled in as the question resolves.

| File | Topic | Status |
| --- | --- | --- |
| `oq-identifiers.md` | The canonical IRI / identity model | Open |
| `oq-namespace-layering.md` | Namespace layering + open-core / multi-adopter model | Open |
| `oq-provenance-confidence.md` | Provenance and confidence of identity declarations | Open |
| `oq-telemetry-bindings.md` | Telemetry bindings (signal → entity) | Open |
| `oq-release-manifest.md` | Release manifest shape (Phase 4) | Resolved — meta-schema matches v0.1.0; generator + handshake remain |
| `oq-ocm-packaging.md` | OCM / GHCR packaging (Phase 5) | Resolved — intentional team decision |
| `oq-schema-classes.md` | Schema class set | Resolved — known/accepted divergence |
| `oq-governance.md` | Governance and CI gates (semver, approval, signed tags) | Open |
