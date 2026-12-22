# Schema Authoring Environment — how it works

This repository authors schema artifacts, validates them on every pull request, and
publishes approved releases as a signed Open Component Model (OCM) Common Transport
Format (CTF) bundle on the GitHub Container Registry (GHCR). The repository is the
publisher. Its scope ends at the GHCR push. The runtime Schema Registry imports from
GHCR and is a separate component.

Two CI workflows run at different times:

- `schema-validation.yml` runs on every pull request and every push to `main`. It
  converts and validates every artifact.
- `schema-release.yml` runs on a `vX.Y.Z` tag or a manual dispatch. It bundles, signs,
  and pushes the release.

The same Go binary runs locally and in CI. Each stage is a subcommand (`convert`,
`validate`, `generate`, `release`, `bundle`) invoked through the `Makefile`.

## End-to-end flow

```mermaid
flowchart LR
    subgraph AUTHOR["Authoring · data-schemas"]
        direction TB
        A1["Author YAML artifacts"]
        A2["Open pull request"]
        A1 --> A2
    end

    subgraph CI["Validation · schema-validation.yml"]
        direction TB
        C1["convert YAML to JSON"]
        C2["validate: schema, context, mapping"]
        C1 --> C2
    end

    subgraph REL["Release on vX.Y.Z tag · schema-release.yml"]
        direction TB
        V["validate (re-run the validation gate)"]
        B["bundle: mint manifest + content"]
        S["sign + verify"]
        P["publish"]
        V --> B --> S --> P
    end

    LEDGER[("releases/revisions.json<br/>committed revision ledger")]
    GHCR[("GHCR<br/>signed OCM CTF bundle")]

    subgraph RUNTIME["Schema Registry · runtime, out of scope"]
        direction TB
        I1["import + verify signature"]
        I2["store + index"]
        I3["Introspection API"]
        I1 --> I2 --> I3
    end

    CONSUMERS["Data Ingestion ·<br/>Semantic Network Builder"]

    AUTHOR --> CI --> REL
    P --> GHCR --> RUNTIME --> CONSUMERS
    B <-. revisions .-> LEDGER

    classDef scope fill:#e8f0fe,stroke:#4285f4;
    classDef state fill:#fef7e0,stroke:#f9ab00;
    classDef out fill:#f1f3f4,stroke:#9aa0a6,stroke-dasharray: 4 3;
    class AUTHOR,CI,REL scope;
    class LEDGER state;
    class RUNTIME,CONSUMERS out;
```

The stages, in detail:

| Stage | What it does |
| --- | --- |
| **Author** | Edit one YAML file per artifact. Identity is derived, never authored: `kind` from the file, `artifactType` from `$id`, `schemaClass` from `x-schema-class`, stores from `x-store`. |
| **convert** | YAML to deterministic JSON (`go.yaml.in/yaml/v3`). Rejects disallowed YAML first: anchors, aliases, merge keys, explicit tags, non-string keys. |
| **validate** | JSON Schema 2020-12 (`santhosh-tekuri/jsonschema/v6`) for schema payloads, and JSON-LD context (`piprate/json-gold`) with `x-describes` resolution for context payloads. Source mapping descriptors are validated at release time. |
| **bundle** | Publisher mints the full v0.1.0 manifest: `artifactRevision` is an opaque ULID carried by the committed ledger `releases/revisions.json` (minted on change, reused while unchanged), plus `canonicalUri`, `createdUnderSchemaVersion`, and `storageCatalog` from `x-store`. Writes the JCS manifest, the `release-content/` tree (one file per `bundlePath`), and `component-constructor.yaml`, then `ocm add component-version` (two resources: manifest `File/v1` + content `Dir/v1` TAR). |
| **sign + verify** | `jsonNormalisationV4alpha1` descriptor normalization. |
| **publish** | `ocm transfer` to GHCR. Component version equals the manifest `schemaVersion`. |

The release reruns `convert` and `validate` before it bundles, so the bytes it ships are
the same deterministic JSON the validation gate checked. The manifest is a build artifact, built
inside the bundle and never committed.

## Artifact identity and classes

```mermaid
flowchart LR
    SM["Schema artifact kinds"]
    SM --> K1["schema"]
    SM --> K2["context (JSON-LD)"]
    SM --> K3["source-mapping"]

    K1 --> SC["schemaClass"]
    SC --> E["entity-type"]
    SC --> G["edge-type"]
    SC --> S["source-record"]

    E --> ET["artifactType values:<br/>device, load-balancer, lb-guest, ..."]
    G --> GT["artifactType is always edge;<br/>edgeType enum: HOSTS, DEPENDS_ON, CONTAINS, ..."]
```

Schema classes sit at the base-model level. The specific types under each class (for
example `load-balancer`) are `artifactType` values, not classes. An edge is
different: its `artifactType` is always `edge`, and the relationship kind is the
`edgeType` enum value.

## Revisions and the release chain

An `artifactRevision` and a content digest are different things, and the manifest carries
both:

- `payload.digest` is the `sha-256` fingerprint of the exact canonical JSON bytes. It is
  deterministic and detects change.
- `artifactRevision` is an opaque, time-ordered ULID — an event label. It is minted when an
  artifact first appears or when its bytes change, and reused otherwise. It is not derived
  from the bytes.

The publisher does not reuse the digest as the revision. Minting a revision only on change
needs state that spans releases, so the committed ledger `releases/revisions.json` holds
it: per logical artifact, the assigned `revision` ULID, the `digest` it was minted for (the
change detector), and the `createdUnderSchemaVersion`. The ledger is not the manifest — it
holds only this revision bookkeeping and the release-chain pointer, so committing it does
not commit the manifest.

```mermaid
flowchart TD
    START["For each artifact at release time"]
    DIGEST["Compute content digest<br/>(sha-256 of canonical JSON)"]
    LOOKUP{"In the ledger?"}
    NEW["Mint a new ULID<br/>createdUnder = this release"]
    SAME{"Digest matches<br/>the ledger?"}
    REUSE["Reuse the stored ULID<br/>createdUnder unchanged"]
    CHANGED["Mint a new ULID<br/>record new digest + this release"]
    MANIFEST["artifactRevision in the manifest"]

    START --> DIGEST --> LOOKUP
    LOOKUP -- "no (new artifact)" --> NEW --> MANIFEST
    LOOKUP -- yes --> SAME
    SAME -- "yes (unchanged)" --> REUSE --> MANIFEST
    SAME -- "no (changed)" --> CHANGED --> MANIFEST

    classDef mint fill:#fce8e6,stroke:#d93025;
    classDef keep fill:#e6f4ea,stroke:#188038;
    class NEW,CHANGED mint;
    class REUSE keep;
```

Releases form a chain. The first release's `previousRelease` is `null`. Every later
release points at its predecessor by `schemaVersion` and that predecessor's manifest
digest, which the ledger records after each build. `changes` is omitted; the publication
pipeline computes it against `previousRelease`.

```mermaid
flowchart LR
    R1["Release 0.1.0<br/>previousRelease: null"]
    R2["Release 0.2.0<br/>previousRelease: 0.1.0 + digest"]
    R3["Release 0.3.0<br/>previousRelease: 0.2.0 + digest"]
    R1 -- "manifest digest" --> R2 -- "manifest digest" --> R3
```

## The provider input and the full manifest

The `release` step and the `bundle` step produce two different documents:

- `release-input.json` (from `make release`) is the provider input: only values derivable
  from the repository — kinds, types, payload digests, dependencies, source. It never
  carries revisions.
- The full Schema Release Manifest (from `make bundle`) is what the publisher mints and
  signs. The authoring environment is the publisher, so it fills every manifest field,
  including `artifactRevision`, `canonicalUri`, `createdUnderSchemaVersion`, and
  `previousRelease`.

The manifest is a build artifact: JCS-serialized (RFC 8785), embedded in the OCM bundle,
and never committed. Given the same artifacts, commit, and ledger, the builder produces the
same manifest bytes. The runtime Schema Registry owns what happens after import (activation,
the `changes` diff, lineage validation); the authoring environment's responsibility ends at
the signed bundle on GHCR.

## Code flow — where each check runs

The tool is one Go binary with five subcommands. Validation is split by stage and by
owner: the authoring tool (`data-schemas`) converts and orchestrates; the `schema-artifacts`
package (imported from the Schema Registry as `pkg/` packages) owns the format and
descriptor validation. The split follows the authoring-vs-release boundary: a schema or
context payload validates at authoring time, but a source-mapping descriptor validates only
at release time, after the ledger has bound a revision selector to every schema reference.

### Manifest types: producer and consumer

The manifest JSON is the boundary between two roles. The authoring tool is the producer:
it assembles the manifest, serializes it to JCS bytes, and ships them. The Schema Registry
is the consumer: it receives the bytes, parses them, and validates them.

The two roles need different Go types. The producer builds a manifest in a local struct
with JSON tags, because the struct is serialized to the manifest bytes; the tags map each
field to its JSON key. The `schema-artifacts` manifest and artifact types carry no JSON
tags and no marshaler: that package parses bytes into its types and validates them, so its
types are populated by its parser, never serialized. The authoring tool uses the
`schema-artifacts` types at every validation call and keeps its own tagged types for
manifest serialization.

### Responsibility Boundary - Schema Authoring Environment vs Schema Registry

```mermaid
flowchart TB
    subgraph LOCAL["data-schemas authoring tool (tools/)"]
        direction TB
        subgraph PKG["pkg/ (reusable, importable)"]
            CONV["convert · YAML to JSON"]
            YF["yamlfeatures · allowed-YAML check"]
            DIG["digest · sha-256"]
            ARTP["artifact · identity discovery"]
            VAL["validate · orchestration + adapters"]
        end
        subgraph INT["internal/ (publisher-private)"]
            REL["release · manifest + ledger"]
            BUN["bundle · CTF assembly"]
            GEN["generate · JSON to gen/"]
        end
    end

    subgraph EXT["schema-artifacts (imported pkg/, read-only)"]
        direction TB
        SA_ART["artifact.ValidatePayloadFormat<br/>JSON Schema + JSON-LD"]
        SA_SM["sourcemapping.Validate<br/>descriptor (release form)"]
        SA_OFF["offline · deny-by-default loaders"]
    end

    VAL --> SA_ART
    REL --> SA_SM
    SA_ART --> SA_OFF

    classDef local fill:#e8f0fe,stroke:#4285f4;
    classDef ext fill:#e6f4ea,stroke:#188038;
    class PKG,INT,CONV,YF,DIG,ARTP,VAL,REL,BUN,GEN local;
    class EXT,SA_ART,SA_SM,SA_OFF ext;
```

### The two validation stages

```mermaid
flowchart TD
    A["author edits YAML"]

    subgraph AUTH["Authoring / PR time — validate subcommand (validation gate)"]
        direction TB
        V0["convert YAML to JSON (convert + yamlfeatures)"]
        V1{"artifact kind?"}
        VS["schema / context:<br/>schema-artifacts artifact.ValidatePayloadFormat"]
        VD["source-mapping descriptor:<br/>structural check deferred (?)<br/>needs revision-free entry point — adoption Request 1"]
        V0 --> V1
        V1 -- schema/context --> VS
        V1 -- source-mapping --> VD
    end

    subgraph RELEASE["Release time — bundle subcommand"]
        direction TB
        R0["release.Build: discover + convert + digests"]
        R1["BuildManifest: mint/reuse ULID via ledger,<br/>set previousRelease, canonicalUri, $id catalog"]
        R2["bind ledger revision onto each source-mapping<br/>descriptor; record bound payload"]
        R3["release.Validate: artifact.Artifact.Validate +<br/>sourcemapping.ValidateRelease + manifest.Parse"]
        R4["JCS manifest + release-content tree + constructor"]
        R5["record release in ledger (write revisions.json)"]
        R0 --> R1 --> R2 --> R3 --> R4 --> R5
    end

    OCM["ocm add / sign / publish to GHCR"]

    A --> AUTH
    AUTH --> RELEASE
    R5 --> OCM

    classDef local fill:#e8f0fe,stroke:#4285f4;
    classDef ext fill:#e6f4ea,stroke:#188038;
    classDef out fill:#f1f3f4,stroke:#9aa0a6,stroke-dasharray: 4 3;
    class V0,R0,R1,R2,R4,R5 local;
    class VS,R3 ext;
    class VD,OCM out;
```

The map, in words:

| Step | Runs when | Owner | Code |
| --- | --- | --- | --- |
| YAML to JSON + allowed-YAML check | authoring + release | data-schemas | `pkg/convert`, `pkg/yamlfeatures` |
| Schema / context payload format | authoring (validation gate) | schema-artifacts | `artifact.ValidatePayloadFormat` via `pkg/validate` adapter |
| Source-mapping descriptor | release only | schema-artifacts | not validated at authoring time; the authoring form carries `id` only, and `sourcemapping.ValidateRelease` needs the revision selectors a release binds |
| Identity discovery (kind/type/class) | authoring + release | data-schemas | `pkg/artifact` |
| Manifest + ULID revisions + chain | release | data-schemas | `internal/release` (+ ledger) |
| Release validation | release | schema-artifacts | `internal/release.Validate` → `artifact.Artifact.Validate`, `sourcemapping.ValidateRelease`, `manifest.Parse` (every release; `manifest.Validate` lineage is the importer's) |
| CTF bundle assembly | release | data-schemas | `internal/bundle` |
| Component build / sign / push | release | `ocm` CLI | `Makefile` / CI, out of this binary |

Why the descriptor is validated only at release time: `sourcemapping.ValidateRelease`
requires each schema reference to carry an exact revision selector. An author cannot know
a release revision, so the authoring form carries `id` only and is not validated against
that parser. At release time the ledger binds an exact revision to every reference,
producing the form the parser requires, so descriptor validation runs then.

## Source mapping structure

This repository binds programs by reference and digest. It does not define or execute the
program language. Program structure (a transformation's targets and sources, the condition
semantics) is owned by the Source Mapping Language (SML) specification at the Schema
Registry. The current descriptor is an SML skeleton: the engine metadata and program
bindings exist, and the program-body structure is reused when the SML specification lands.

Two source-mapping validations are pending, with separate blockers:

- **Descriptor structure** (shape, engine metadata, program bindings, schema reference
  existence and class) is revision-free but blocked at authoring time because the current
  `sourcemapping` parser requires a revision selector. It unblocks when the Schema Registry
  adds a revision-free entry point (adoption Request 1). Release-time validation already
  covers it.
- **Program bodies** (a condition is valid CEL, a transformation is valid SML, each is
  well-formed against the source schema) has no validator yet. It is pulled in when the
  Schema Registry's SML package is available. This is separate from and later than the
  structural check; the revision-free entry point does not provide it.

```mermaid
flowchart TD
    D["descriptor.yaml<br/>id, sourceSchema, engine (ocg-sml), programs"]
    D --> CP["condition program (optional)<br/>CEL text, bound by ref + digest"]
    D --> TP["transformation programs (one or more)<br/>SML document, bound by ref + digest"]
    D -.references.-> SS["source-record schema"]
    TP -.targets.-> CS["canonical schema (entity/edge)"]

    TP -.->|program-body validation: valid CEL / SML,<br/>well-formed against source schema| SML["SML package (Schema Registry)<br/>program-body validation — pending (?)<br/>pulled in when the SML package lands"]

    note["One source schema can have many mappings,<br/>each with a condition. The registry exposes all<br/>candidates; the runtime engine evaluates conditions<br/>and runs transformations at runtime."]

    classDef pending fill:#fff,stroke:#9aa0a6,stroke-dasharray: 4 3;
    class SML pending;
```

## Where the pieces are defined

- Repository structure, artifact formats, schema classes, YAML constraints: the Schema
  Authoring Environment design document in the autonomous-operations docs repository.
- Release manifest format (v0.1.0): the Schema Introspection API SDD.
- OCM CTF bundle format: the Schema Release Importer SDD.
- Tooling libraries: ADR AO-008.
- Source mapping language and runtime engine: backlog #366.
