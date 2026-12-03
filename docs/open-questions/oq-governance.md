# OQ: Governance and CI gates

Open-questions tracker (`oq-`). Status: OPEN. From the spec authoring-env sweep
(2026-11-21). These are authoring-process requirements the spec MANDATES that our CI /
repo controls must satisfy.

## Hard MUSTs from the spec

Semantic versioning + compat rules (`schema-registry/index.md` ~32-37), verbatim:

> "The schema MUST be versioned using semantic versioning (MAJOR.MINOR.PATCH). - A schema
> change that adds types or properties MUST be backwards-compatible and increment the
> MINOR version. - A schema change that removes or renames types or properties MUST
> increment the MAJOR version and require graph migration."

Approval gate (`schema-registry/index.md` ~52), verbatim:

> "The Schema Registry MUST require Data Center Intelligence Engineer approval for a schema
> change before it takes effect."

Logical-type rules (`schema-registry/index.md` ~210, 222-227):

> "A logical artifact type MUST be unique within an artifact kind." / SHOULD match
> `[a-z0-9]+(?:-[a-z0-9]+)*` / "MUST not reuse a logical artifact type after retirement."

Authoring controls (adr-012 ~62-64, 130-131):

> "Protected refs, signed release tags, and exportable approval evidence become required
> controls." / "CI can validate schemas, contexts, bindings, dependencies, and
> compatibility before publication."

## What our authoring env must add to satisfy these

- **Compatibility check in CI**: detect add-types/props (→ MINOR) vs. remove/rename
  (→ MAJOR) against the previous release, and verify the declared `schemaVersion` bump
  matches. Needs the diff (Martin's `manifest.Diff` later; our own meanwhile).
- **Logical-type uniqueness + no-reuse-after-retirement + the `[a-z0-9-]+` pattern**:
  a CI check across the artifact tree and against the release-manifest stack history.
- **Protected branch + signed release tags + exportable approval evidence**: repo/CI
  config (ties to backlog #139 settings.yml / branch protection).
- **Draft 2020-12** is the fixed JSON Schema dialect (schema-registry ~79) — we already
  compile as 2020-12.

## Open points

- **Approver role naming conflict**: schema-registry says "Data Center Intelligence
  Engineer" (~52); canonical-telemetry-model (~49) says new `artifact_type` values need
  "OCG Project Team" approval; adr-008 says "reviewer with domain knowledge." Pick ONE
  canonical approver identity for our governance docs / CODEOWNERS. Confirm with owners.
- Does the compatibility (MINOR/MAJOR) check belong in our CI now, or wait for Martin's
  `manifest.Diff`? (Interacts with [[oq-release-manifest]] and the deferred
  schemaVersion-diff-derivation task.)
- "require graph migration" on MAJOR — out of our scope (runtime), but do we need to EMIT
  a migration-required flag in the manifest change summary?
- Signed release tags: which signing key / trust policy? (Ties to the OCM signing question
  in [[oq-ocm-packaging]] if we go that route.)

## References

- `spec-ocg/components/schema-registry/index.md` (semver + compat MUSTs; approval;
  logical-type rules; Draft 2020-12).
- `spec-ocg/adrs/adr-012/index.md` (Git authoring; protected refs, signed tags, approval
  evidence; CI validation scope).
- `spec-ocg/adrs/adr-008/index.md` (proposal workflow; "reviewer with domain knowledge").
- `canonical-telemetry-model/index.md` (~49, "OCG Project Team" approval — naming conflict).
