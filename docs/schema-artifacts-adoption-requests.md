# Requests to the Schema Registry: schema-artifacts adoption

This repository validates its artifacts through the Schema Registry's `schema-artifacts`
Go package. Two aspects of the current package force a validation gap at authoring time and
a duplicate set of serialization types. Each request below states the ask, then why.

## Request 1: a revision-free descriptor validation entry point

**Ask:** add a `sourcemapping` entry point that runs the `Parse`-level structural checks
(descriptor shape, format version, engine metadata, program references and digests,
cardinality) and treats schema references as `id`-only, without requiring or resolving a
revision or version selector.

**Why:** every current entry point requires each schema reference to carry exactly one
selector. `Parse` rejects a selector-less reference; `Validate` and `ValidateRelease`
resolve the selector against a release lineage. Authored descriptors carry `id` only — the
selector is bound at release time from the revision ledger. So at authoring time, in a pull
request, this repository can run none of the package's descriptor validation, not even
`Parse`. Descriptor conformance is validated only at release time. A pull request author
does not see a breaking source-mapping error during review.

The blocked checks are revision-free: descriptor shape, program bindings, and schema
reference existence and class. Program-body validation (valid CEL or SML, well-formedness
against the source schema) is out of scope here and is expected from the SML package.

## Request 2: producer-side serialization support

**Ask:** add JSON tags, an exported marshaler, or a constructor to the producer-facing
types; or document that producers maintain their own serialization types.

**Why:** `artifact.Artifact` and `manifest.Manifest` are validate-only — no JSON tags, no
marshaler, no constructor. This repository is the producer, so it keeps its own JSON-tagged
`Manifest` and `ManifestArtifact` structs to emit the manifest, then validates the emitted
bytes with the Registry types. The two struct sets are a deliberate duplication, justified
only because the Registry types cannot emit JSON. A decision here settles whether that
duplication is permanent.

## Open point

Confirm the intended split for `manifest.Validate`: the producer validates its own
artifacts and the initial manifest; the Registry importer validates lineage across
releases.

This repository calls `manifest.Validate` only for an initial release (null predecessor,
empty history), where it is self-contained. A non-initial release needs
`Context.History` to carry the trusted, previously validated predecessor manifests for the
lineage, diff, and version-increment checks. The producer does not retain published
history — the importer does — so this repository cannot supply it and skips
`manifest.Validate` for later releases. A related constraint: `manifest.Validate`
re-parses the manifest's own source-mapping payload as a descriptor and requires revision
selectors, so this repository records the bound descriptor as the payload.
