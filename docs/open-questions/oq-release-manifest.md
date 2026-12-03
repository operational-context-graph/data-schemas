# OQ: Release manifest shape (Phase 4)

Open-questions tracker (`oq-`). Status: RESOLVED (meta-schema) 2026-11-21 — the full
v0.1.0 field set is now encoded; the manifest GENERATOR and the Martin handshake remain.
From the spec authoring-env sweep.

## RESOLUTION (2026-11-21)

`schemas/release-manifest.schema.json` was rewritten to match the Schema Release Manifest
Specification v0.1.0 (`docs/schema-release-manifest-v0.1.0.md`) exactly: the full
`previousRelease` object, `source{repository,commit}`, the complete artifact entry
(artifactRevision, createdUnderSchemaVersion, schemaClass, targetSchemaVersion,
canonicalUri, payload byte-descriptor with `digest`, resources, dependencies),
schemaContextBindings, uriCatalog, storageCatalog (fixed store ids), and the changes
block with compatibility/impact enums. schemaClass enum includes `identifier-type`
(spec) alongside our set so a released manifest validates.

Still to do (NOT in this change): the Phase 4 GENERATOR that emits a real manifest — JCS
(RFC 8785) serialization, the deterministic change-summary diff, resource/bundlePath
assembly, and binding each program file to a resource name. Plus the Martin handshake
items below.

The detail below is retained as the field reference.

## Handshake — `canonicalUri` `/v1` discrepancy (2026-12-02)

Martin's `schema-artifacts` Go validator `artifact.ValidateCanonicalURI`
(`services/schema-registry/pkg/schema-artifacts/artifact/artifact.go`) requires the
`canonicalUri` path to be `/v1/resources/{kind}/{artifactType}/{revision}`.

The authoritative manifest spec (`schema-introspection-api.md`, `origin/sdd/schema-registry`)
shows `canonicalUri` WITHOUT `/v1`: `https://<origin>/resources/{kind}/{type}/{revision}`
(worked manifest example). The `/v1/...` paths in that SDD are the registry's Schema
Introspection API HTTP endpoints (the serving layer's API version), not the manifest field.

Our generator emits the SDD form (`/resources/...`, no `/v1`), matching the spec. So:
- We do NOT change our `canonicalUri`; it matches the authoritative manifest example.
- We do NOT adopt his `manifest.Validate` (it would reject our spec-correct URI and enforce
  registry-side closure that is the registry's responsibility, not the authoring env's).
- ACTION: confirm with Martin that `/v1` belongs only to the Introspection API route and the
  manifest `canonicalUri` is `/resources/...` per his SDD — i.e. his `ValidateCanonicalURI`
  `/v1` requirement is a validator bug relative to the SDD, OR the SDD examples are stale and
  the manifest field is changing to `/v1`. Resolve before adopting his manifest validator.

## The question

What MUST a Schema Release Manifest contain, and does our planned shape (and our
content-digest revision decision) match the spec?

## Authoritative required fields

`spec-ocg/components/schema-registry/index.md` (~lines 128-141) — the manifest SHOULD
contain, verbatim:

> "- The selected schema version. - The predecessor schema version. - The source commit
> and release provenance. - Every logical artifact identifier and artifact revision. -
> Every schema classification and artifact creation version. - Every target schema version
> for source mappings and ontology alignments. - Every media type, retrieval URI, byte
> length, and SHA-256 digest. - Every schema-to-context binding. - Statically discoverable
> dependencies for every artifact kind. - A URI and IRI catalog for online and offline
> resolution. - A catalog mapping logical artifacts to the OCG stores where their data
> should be stored. - A deterministic change summary."

Manifest integrity (index.md ~143-145), verbatim:

> "An external release descriptor contains the digest of the exact manifest bytes. The
> manifest MUST NOT contain its own digest because that would create a self-reference."

adr-015 example per-artifact entry fields: `kind`, `artifactType`, `schemaClass`
(schemas only), `artifactRevision`, `createdUnderSchemaVersion`, `targetSchemaVersion`
(source-mappings only), `canonicalUri`/`requestedIri`/`href`, `mediaType`, `size`,
`digest`. Top-level: `selectedSchemaVersion`, `previousVersion`, `sourceCommit`,
`schemaContextBindings[]` (`schemaRevision` + `contextRevisions[]`), `uriCatalog{}`.

## What this changes vs. our current `release-manifest.schema.json`

Our first-pass meta-schema is missing spec-required items:
- **IRI catalog** (we have only a uriCatalog placeholder) — spec wants URI AND IRI.
- **storageCatalog** (logical artifact → OCG store) — we stubbed it; spec requires it.
- **Statically discoverable dependencies per artifact** — we have a `dependencies[]` but
  must confirm it is "statically discoverable" per kind.
- **`createdUnderSchemaVersion`** per artifact — we do not have it.
- **`targetSchemaVersion`** on source-mapping entries — we do not have it.
- **Separate `artifactRevision` AND `digest`** — see the contradiction below.
- The manifest's own digest lives in an EXTERNAL release descriptor, not the manifest.

## CONTRADICTION: revision vs digest — RESOLVED (our side), confirm with Martin

RESOLVED 2026-11-21: the authoring env emits only the **content digest** per artifact
(deterministic, stateless). The downstream **Schema Registry mints the opaque ULID
`artifactRevision`** at import, keyed on the digest, and owns revision history. We keep no
revision state. See `.claude/PLANS/decision-q10-revision-form.md`.

Still to confirm with Martin (registry/importer owner): whether the importer expects an
`artifactRevision` slot from us, and who sets `createdUnderSchemaVersion` /
`targetSchemaVersion` (likely the registry). Listed in the decision doc's "Confirm with
Martin" section.

## Open points

- Adopt the full spec field list for `schemas/release-manifest.schema.json`?
- Revision: opaque/ULID + separate digest (spec) vs our digest-only.
- Where do storageCatalog / schemaContextBindings get AUTHORED vs. derived at release?
  (This was the old Q19.)
- Who assigns `createdUnderSchemaVersion` and how is it carried across releases?

## References

- `spec-ocg/components/schema-registry/index.md` (manifest field list, versioning model,
  integrity rule).
- `spec-ocg/adrs/adr-015/index.md` (manifest JSON example; ORAS variant is the REJECTED
  option — see [[oq-ocm-packaging]]).
- `.claude/PLANS/decision-q10-revision-form.md` (reopened).
