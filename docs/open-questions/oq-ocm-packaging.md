# OQ: OCM / GHCR packaging (Phase 5)

Open-questions tracker (`oq-`). Status: RESOLVED 2026-11-21. OCM/GHCR is a confirmed,
intentional team decision. From the spec authoring-env sweep.

## RESOLUTION (2026-11-21)

Confirmed by the user: "the importer pulls the OCM bundle from GHCR and continues
downstream — it is an assured process." So OCM → GHCR is a DELIBERATE team decision for
schema releases, overriding adr-015's PostgreSQL-import path. Phase 5 (OCM CTF bundle,
signed, pushed to GHCR) stays as planned. This is an intentional off-(schema-)spec choice,
not an accident: the OCM/CTF/signing precedent is the spec-ao runtime-IAP standard, and the
team applies the same transport to schema releases. The Schema Release Importer consumes
the OCM bundle from GHCR.

Not a blocker anymore. The detail below is retained as the rationale/reference.

## The question

Our plan (IMPLEMENTATION-PLAN.md Phase 5, and the task DoD) is to bundle a release as an
OCM CTF archive, sign it, and push to GHCR. Is that a spec requirement, or our own choice?

## Finding: OCM/GHCR is NOT a schema-registry spec requirement

The OCG schema-registry spec does NOT require OCM, CTF, GHCR, or signing for schema
releases. The spec's schema release path (adr-012) is:

  Git repo → CI validation → Schema Release Importer → PostgreSQL-backed RESTful
  Introspection API.

adr-015 chose a purpose-built PostgreSQL registry (Option 1) and **explicitly REJECTED**
the OCI/ORAS option (Option 3). adr-015 (~709-721), verbatim:

> "The decision is to build the Schema Registry with a purpose-built, RESTful Schema
> Introspection API using a relational database (PostgreSQL)... A purpose-built Schema
> Registry is favored to such an approach for its scalability, efficiency..."

The only "bundle" in the schema spec is a download convenience endpoint
`GET /v1/releases/{schemaVersion}/bundle` ("Download the complete release as an archive"),
with NO format mandated.

OCM / CTF / signing requirements DO exist — but in `spec-ao/requirements/nfr/
implementation-standards.md`, and they apply to **runtime IAP components** (Analysis
Engine, Automation Forge, LLM/ML containers), NOT to schema artifacts:

> "All IAP components MUST be packaged using the Open Component Model (OCM)... All
> components MUST be cryptographically signed." / "OCM components MUST be packaged into
> OCM Common Transport Format (CTF) archives for offline transfer."

## Why we were doing OCM/GHCR anyway

Our MEMORY records GHCR as "Jane's confirmed deploy target (not stated in the SDD)" and
the task DoD mentions OCM bundling on #232. So OCM/GHCR is a STAKEHOLDER/LOCAL decision,
not a spec mandate. That may be perfectly valid (the team wants OCM transport), but it
should be confirmed as a deliberate off-spec choice, not assumed from the spec.

## Open points (blocks Phase 5)

- Is OCM/GHCR an intentional team decision for schema releases, overriding adr-015's
  PostgreSQL/importer path? Confirm with Martin / Jane / the OCG owners.
- If yes: model the OCM/OCI structure on adr-015's REJECTED ORAS section (it provides a
  complete template — artifactType media types like
  `application/vnd.apeiro.schema-registry.schema.v1+json`, config blob per artifact,
  release = OCI image index, `subject`/referrers for revisions, `oras cp` for release
  copy). Understand this re-adopts an option the spec turned down.
- If no: Phase 5 changes from "OCM bundle to GHCR" to "produce the release manifest +
  artifact blobs for the Schema Release Importer" (no OCM at all).
- Either way: the importer-facing contract (what the registry ingests) is the real target;
  the transport (OCM vs plain archive) is secondary.

## References

- `spec-ocg/adrs/adr-015/index.md` (PostgreSQL chosen; ORAS/OCI rejected; the rejected
  section is the OCI template if we go that way).
- `spec-ocg/adrs/adr-012/index.md` (Git → CI → importer authoring path; protected refs,
  signed release tags, exportable approval evidence).
- `spec-ao/requirements/nfr/implementation-standards.md` (OCM/CTF/signing — runtime IAP
  only, not schema).
- MEMORY: GHCR is Jane's confirmed target; OCM bundling is a #232 DoD line.
