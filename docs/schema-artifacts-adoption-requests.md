# Requests to the Schema Registry: schema-artifacts adoption

This repository validates its artifacts through the Schema Registry's `schema-artifacts`
Go package. Two aspects of the current package force this repository to leave a validation
gap at authoring time and to maintain duplicate serialization types. This document states
both and the change requested of the Schema Registry for each.

## Request 1: a revision-free descriptor validation entry point

The `sourcemapping` package validates a descriptor's structure and its program bindings,
not program behavior. `Parse` checks descriptor shape, format version, lexical selectors,
engine metadata, and transformation cardinalities. `Validate` adds descriptor byte
integrity, program resource ownership and digest matching, dependency resolution, and
schema reference resolution against a release lineage. The package never opens or compiles
program bytes: `engine.language` (`ocg-sml`) and `languageVersion` are opaque publisher
metadata, and program bytes (`.cel`, `transformation.json`) are checked only for digest
integrity and binding. Program-body validation — whether a condition is valid CEL, whether
a transformation is valid SML, whether either is well-formed against the source schema — is
not done here. This repository expects that validation to come from the Schema Registry's
SML package and to run once that package is available; the current package validates only
the descriptor envelope and its schema references.

Both entry points require every schema reference to carry exactly one revision or version
selector. `Parse` enforces this (it rejects a selector-less reference), and `Validate`
resolves the selector against a release lineage. A release binds those selectors from the
revision ledger. At authoring time, in a pull request, no release exists, so there is no
revision to bind.

The gap is structural to the current API, not a consequence of this repository's current
content. Even the structural entry point `Parse` cannot run against an authored descriptor
(schema references carry `id` only). So at authoring time this repository can run none of
the package's descriptor validation: not `Validate`, not `ValidateRelease`, and not the
structural `Parse`. Adding more source mappings does not change this; the authoring form
has no revision to supply, so the same block applies to every descriptor, now and later.

This repository therefore does not validate source mapping descriptors at authoring time.
Descriptor conformance is validated at release time (`make bundle` →
`internal/release.Validate` → `sourcemapping.ValidateRelease`), after the ledger binds
revisions. A pull request author does not see a breaking source-mapping conformance failure
during review; it surfaces at release time.

The checks lost at authoring time are revision-free and catch real authoring errors in
review. Three examples:

- Descriptor shape and required fields. A descriptor missing a required field, or carrying
  a malformed format version or engine metadata block, is rejected by `Parse` structure
  checks.
- Program reference bindings: every declared program reference resolves to a program
  resource the descriptor actually carries.
- Schema reference existence and class: each schema `id` resolves to a known schema, and
  each transformation target is a canonical schema.

None of these needs a revision. They are blocked only because `Parse` rejects an `id`-only
reference. Program-body validation (valid CEL, valid SML, well-formedness against the source
schema) is not among them and is expected from the SML package regardless.

Requested change: a revision-free structural entry point that performs the `Parse`-level
checks (descriptor shape, format version, engine metadata, program references and digests,
cardinality) and treats schema references as `id`-only, without resolving or requiring a
revision or version selector. This repository would call it at authoring time and keep
`sourcemapping.ValidateRelease` at release time.

## Request 2: producer-side serialization support

The `artifact.Artifact` and `manifest.Manifest` types are validate-only: they carry no
JSON tags and no marshaler, and the package ships no constructor. This repository is the
producer; it constructs and serializes the manifest.

This repository keeps its own JSON-tagged `Manifest` and `ManifestArtifact` structs for
serialization, because the Registry's untagged types cannot emit the required JSON.
Validation uses the Registry types through a round-trip: this repository emits the JSON
bytes, then validates those bytes with the Registry validators. The two struct sets are a
deliberate duplication, justified only because correct JSON requires tags the Registry
types lack.

A related coupling: `manifest.Validate` re-parses the manifest's own source-mapping
payload bytes as a descriptor and requires them to carry revision selectors. This
repository therefore records the bound (selector-bearing) descriptor as the manifest
payload. Full `manifest.Validate` runs only for an initial release, because a later
release needs trusted predecessor history that the producer does not retain.

Requested change: either JSON tags, an exported marshaler, or a constructor on the
producer-facing types; or a documented statement that producers maintain their own
serialization types. Either settles whether the duplication is permanent.

## Open points for the Registry

- Whether the Registry will add a revision-free authoring-time descriptor entry point.
- Whether the Registry will add producer-side serialization support, or confirm that
  producers own it.
- Whether `manifest.Validate` is intended for producer use, or only for the Registry
  importer that holds published history.
