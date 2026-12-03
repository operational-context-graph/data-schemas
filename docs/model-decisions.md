# Canonical model decisions

This page records the modeling decisions behind the canonical schema artifacts in this
repository. The authoritative design documents and ADRs live in the autonomous-operations
documentation repository. This page captures the decisions made while authoring the first
artifact set. Reconcile it with the Schema Authoring Environment design document and the
Schema Registry classification catalog when they land.

## Schema classes

An artifact's `schemaClass` sits at the base-model level of the canonical model. The three
maintained classes are `entity-type`, `edge-type`, and `source-record`. `identifier-type`
is deferred pending evaluation.

The specific types within a class are `artifactType` values, not classes. For example
`device` and `load-balancer` are `artifactType` values of class `entity-type`.

## Identity is derived from the artifact

The tooling derives an artifact's identity from the artifact document itself:

- `kind` comes from the payload filename (`schema.yaml`, `context.yaml`,
  `descriptor.yaml`).
- A schema's `artifactType` comes from the last path segment of its `$id`. The `$id` is
  version-free (`.../schema/load-balancer`): a schema is versioned at the release level
  (semantic `schemaVersion`) and by its per-release `artifactRevision`, per the Schema
  Registry spec, not by an author-maintained `$id` version. An author never knows the
  revision at authoring time, so it cannot live in `$id`.
- A context's `artifactType` comes from the schema it annotates, named by `x-describes`
  (that schema's `$id`); a JSON-LD context has no `$id` of its own, so its identity is the
  relationship "context for X," which the tooling also verifies resolves to a real schema.
- `schemaClass` is the authored `x-schema-class` keyword inside the schema. It is the one
  identity field that is not derivable from anything else.

This keeps identity out of the folder structure. A folder is human organization only; the
tooling never reads identity from a folder name. The `x-schema-class` and `x-describes`
keywords are project-neutral and use the `x-` extension prefix, which JSON Schema and
JSON-LD ignore, so the documents stay valid.

## artifactType is an open string, not an enum

An entity's `artifactType` is an open string. Each entity schema pins its own value with
a JSON Schema `const`, for example `const: load-balancer`. The canonical model lists
entity examples such as `PhysicalAsset` and `OperationalResource` as placeholders for
families of concrete types, not as a closed set.

An edge is different. Its `artifactType` is always the constant `edge`. The relationship
kind is the `edgeType` field, which is a closed enum.

## Name nodes by what they are, not by their family

A node's `artifactType` names what the thing is, not the family it belongs to. The node
is `load-balancer`, not `network-device`. `network-device` is a family that also covers
routers, switches, and firewalls. A family name is not a node.

A load balancer is a first-class node. It carries the facts that explain service impact:
the tenants it hosts and the addresses it serves. A family name as the node type discards
that discriminator. Root-cause analysis then cannot tell a load balancer from a router.

## Physical device and logical role are separate entities

A physical device and the role it fills are two entities. `device` is the physical
racked unit. `load-balancer` is the role. A `device HOSTS load-balancer` edge joins them.

The `device` schema carries physical facts: `manufacturer`, `model`, `serial`,
`assetTag`, `rack`, and `site`. The `load-balancer` schema carries functional facts: the
tenants it hosts and, later, the addresses it serves. Every entity also carries the
base-model fields `iri`, `artifactType`, `sourceSystem`, `sourceId`, `name`, and the
source timestamps.

`device` is not a `physical-asset` catch-all. A rack, a cable, and a power unit are their
own types, not devices. A device is a powered, functional, rack-mounted unit.

## The device-to-role edge is composition, not inheritance

`device HOSTS load-balancer` is a composition edge between two instances. It is not
inheritance. The role does not inherit the device's attributes.

The test: a load balancer has no serial number. A serial identifies a physical unit. A
role has none. The device and the role have independent lifecycles:

- On hardware replacement, the box changes but the role persists. A new unit with a new
  serial takes over the same tenants and addresses.
- One device can fill multiple roles, for example a load balancer and a firewall.
- A high-availability pair is two devices realizing one role.

The NetBox device record carries both the physical facts and the role in one record with
one id. The two entities are therefore one-to-one in that source today. That
one-to-one relationship is not guaranteed, so the split keeps the lifecycles independent.

The only inheritance in the model is schema-level: every entity carries the base-model
fields. That inheritance is not a graph edge.

## Edge verbs

The `edgeType` enum is a closed set. Each verb has one meaning and reads in the forward
direction.

| Verb | Meaning | Example |
| --- | --- | --- |
| `CONTAINS` | Physical or spatial containment. | `rack CONTAINS device` |
| `HOSTS` | A substrate runs or realizes the thing on top. | `device HOSTS load-balancer` |
| `ASSIGNED` | A floating resource binding that can move. | `tenant ASSIGNED ip-address` |
| `SERVES` | Functional provision; the forward of `DEPENDS_ON`. | `load-balancer SERVES application` |
| `MEMBER_OF` | Membership in a grouping or peer set. | `device MEMBER_OF cluster` |
| `DEPENDS_ON` | A functional dependency. | `application DEPENDS_ON load-balancer` |

`SERVES` is reserved. No first-pass mapping uses it. Do not use `SERVES` for a resource
binding; that relationship is `ASSIGNED`.

The full first-pass enum is `CONTAINS`, `CONNECTS_TO`, `FEEDS`, `TERMINATES_AT`,
`PEERS_WITH`, `HOSTS`, `MEMBER_OF`, `SERVES`, `DEPENDS_ON`, and `ASSIGNED`.

Future relationships need new verbs. A controller-to-managed relationship needs
`MANAGES`, for example `replicaset MANAGES pod`. A dynamic selector relationship needs
`ROUTES_TO`, for example `service ROUTES_TO pod`. Do not overload `MEMBER_OF` for
ownership. Add these verbs when a mapping needs them and reconcile with the classification
catalog.

## IP addresses are nodes

An IP address is a node, not a property. A virtual IP is static but floats to the standby
peer on failover. Its identity stays fixed while its binding moves. An edge with a
valid-time can express a moving binding; a property cannot.

The first pass defers authoring the `ip-address` node and its `ASSIGNED` edge. The
`ASSIGNED` verb is in the enum so the edge is ready.

## Target chain

The big-picture model is a chain from region to address:

```text
region CONTAINS site CONTAINS rack CONTAINS device
device HOSTS load-balancer HOSTS tenant ASSIGNED ip-address
```

The first pass authors `device`, `load-balancer`, and `lb-guest`, plus the
`device HOSTS load-balancer` and `load-balancer HOSTS lb-guest` edges. The `region`,
`site`, `rack`, and `ip-address` nodes are deferred.

## Declare at authoring, bind at release

Some values are declared by the author but their concrete form is bound when a release is
built, not written by hand. This keeps authored artifacts free of values an author cannot
know before a release exists.

- A source mapping's schema references (`sourceSchema`, `targetSchema`) are authored as
  `id` only. The release binds the revision or version selector. A schema reference is an
  `id` plus at most one selector: `revision` (an exact artifact revision) or `version` (a
  schema-release selector). The two selectors are distinct and are kept as the Schema
  Registry defines them.
- An artifact's `artifactRevision` is an opaque, time-ordered ULID, minted by the publisher
  at release time and carried forward in the committed revision ledger
  (`releases/revisions.json`). A new revision is minted when an artifact first appears or
  its content changes, and reused while unchanged. It is distinct from the content digest
  (the SHA-256 of the canonical JSON bytes), which the manifest also carries. See
  [architecture.md](architecture.md#revisions-and-the-release-chain).
- The release semantic version (`schemaVersion`), `createdUnderSchemaVersion`,
  `targetSchemaVersion`, and `canonicalUri` are bound at release time.

## Program references are resource names

A source mapping stores its programs as resources with role `program`. A descriptor's
`programRef` is a manifest-local resource name, not a file path. The authoring rule is
that the resource name equals the on-disk program filename within the mapping directory.
This conforms to the Source Mapping Descriptor and Schema Release Manifest v0.1.0 formats.
