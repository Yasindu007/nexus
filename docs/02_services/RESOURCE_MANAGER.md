# NEXUS — Resource Manager (Service Specification)

**Layer:** Services (first document in this tier — builds on the full
Design tier: Core Resource Model, Vertical Slice, Platform Blueprint,
DDD, System Architecture, Control Plane Spec, API Standards)

Follows `SERVICE_SPEC_TEMPLATE.md`.

---

## 1. Purpose

Resource Manager is the generic substrate (DDD, Section 2 — a Generic
subdomain) every bounded context's aggregates are persisted and
reconciled through. It's NEXUS's equivalent of the Kubernetes API Server
plus Controller Manager combined: the thing with no business opinions of
its own that everything else depends on. It **orchestrates**
reconciliation — it does not itself know how to actuate any specific
kind of infrastructure; that's always delegated (Section 3).

## 2. Responsibilities

- Persist the base Resource envelope (`metadata`/`spec`/`status`, Core
  Resource Model Section 2) for every Resource kind.
- Enforce base-envelope validation (Core Resource Model, Section 8):
  immutability of `resourceId`/`kind`/`organizationId`, `name`
  uniqueness within parent scope, optimistic concurrency via
  `resourceVersion`.
- **Orchestrate** the reconciliation loop (System Architecture, Section
  4) for reconcilable kinds — determine drift, delegate actuation to the
  owning context's domain service and a Deployment/Capability Provider,
  persist the result. See Section 9's formal Reconciliation Contract for
  exactly where orchestration ends and delegated execution begins.
- Detect drift (D-001) via periodic re-observation, independent of
  `spec` changes.
- Emit the automatic per-kind lifecycle events (Core Resource Model,
  Section 5.2) for every mutation.
- Directly own the Tenancy context's aggregates: Organization, Team,
  Project, Environment (Blueprint, Section 2; DDD, Section 3.1).
- Provide the generic `UpdateResource`/`ArchiveResource` primitives
  other contexts' named Actions are built on top of.
- Technically enforce "one logical datastore per bounded context"
  (System Architecture, Section 3) even where Resource Manager is the
  physical implementer for multiple contexts — logical schema
  separation, no cross-schema joins, regardless of physical engine.

## 3. Non-responsibilities

Stated explicitly because this is the service most likely to slowly
absorb business logic it shouldn't own:

| Owns | Never owns |
|---|---|
| The Resource envelope (`metadata`/`spec`/`status` shape and validation) | Business validation specific to a kind (e.g. a Secret's encryption requirement) |
| Resource lifecycle (create/update/archive/delete mechanics) | Deployment/actuation logic (delegated to owning-context reconcilers and Providers) |
| Reconciliation **orchestration** (Section 9) | Reconciliation **execution** — always delegated |
| Resource persistence | Audit history (Control Plane's Audit Log) |
| Drift detection | RBAC/AI-policy decisions (Control Plane's Policy Engine) |
| Automatic lifecycle events | Resource Graph traversal/edges (D-018) |
| Storage of `status.conditions` | **Authorship** of condition content for reconcilable kinds — see Section 9's note on Conditions ownership |

## 4. Owned Resources

Directly owns the Tenancy aggregates (Organization, Team, Project,
Environment) — their full `spec`/`status` shape is Tenancy-specific
detail, not repeated here. For every other kind, Resource Manager owns
the *envelope infrastructure* (Section 2) while the kind's business
`spec` schema belongs to its owning context's own document.

## 5. Owned Platform Actions

| Action | Input | Risk tier | Long-running? |
|---|---|---|---|
| `CreateOrganization` | name, initial owner | Medium | No |
| `CreateProject` | organizationId, name | Low | No |
| `CreateEnvironment` | projectId, name | Low | No |
| `UpdateResource` *(generic primitive)* | resourceId, field diff, resourceVersion | Varies — inherits the calling context's Action's declared tier | No |
| `ArchiveResource` *(generic primitive)* | resourceId, resourceVersion | Medium | No |
| `DetachResource` | resourceId, confirmation | Medium | No |
| `AdoptResource` | resourceId, target infrastructure reference | Medium | Yes — requires a live-state read (Section 9) |

`UpdateResource`/`ArchiveResource` are not meant to be called directly
by end users — they're the primitives a context's own named Action
(`ScaleApplication`, say) invokes internally after its own domain
validation. They're listed as Resource Manager's own Actions because
Resource Manager is what actually enforces the envelope rules on them
(Section 8 of the Core Resource Model), regardless of which context's
Action triggered the call.

## 6. Published / Consumed Events

**Publishes:** `<Kind>Created`, `<Kind>Updated`, `<Kind>Deleted`,
`<Kind>Archived` for every kind (Core Resource Model, Section 5.2) —
this is the broadest event set of any service, since it's automatic and
universal rather than kind-specific. Also `ResourceAdopted` (Section 9).

**Consumes:** nothing from the Integration Event bus. Reconciliation's
"observe current state" step watches Deployment/Capability Providers
directly (a technical polling/watch relationship against infrastructure,
Section 9), not a domain-event subscription — Providers aren't bounded
contexts publishing Integration Events, they're infrastructure.

## 7. Public Queries

`GetResource(resourceId)`, `ListResources(kind, organizationId,
filters)` — the generic query surface most `GET` endpoints in API
Standards resolve through, except Secret/Certificate, which route to the
Secret Backend Provider instead (System Architecture, Section 3 table).

## 8. Persistence

Relational OLTP Database contract (System Architecture, Section 7.2).
Resource Manager operates multiple logical schemas — one per bounded
context it backs — never one shared table space for every kind, so the
"no cross-context datastore access" invariant (System Architecture,
Section 8) stays real even though Resource Manager is the single
physical implementer for most contexts.

**Required implementation property, stated explicitly because it's easy
to miss:** writing the Resource row and publishing its lifecycle event
must be atomic from the outside observer's perspective — a mutation that
commits but crashes before publishing would silently violate runtime
invariant #3 ("every mutation emits at least one event," System
Architecture Section 8). This needs a transactional-outbox pattern (or
equivalent) at the storage layer; specific technology deferred to the
Technology tier, but the *property* is a Services-tier requirement, not
optional hardening.

## 9. Reconciliation (orchestrated here, executed elsewhere)

The core defining behavior for reconcilable kinds (Application,
Database, Certificate — Core Resource Model, Section 3 table). Loop
shape per System Architecture, Section 4. Non-reconcilable kinds
(Organization, Team, Project, Environment, Secret, Configuration Pack,
etc.) get pure CRUD plus envelope validation — no reconciliation loop
runs for them.

### The Desired State Pipeline (named here, referenced everywhere else)

The full path a mutation takes, named once so future documents can
reference it instead of redrawing it:

```
Action → Validation → Persist Spec → Emit Event → Reconciliation Queue
  → Observe → Diff → Plan → Apply → Verify → Update Status
```

### The Reconciliation Contract

Resource Manager orchestrates this interface; it does not implement
`Apply()` itself for any specific kind — that's always a kind-specific
Reconciler owned by the relevant context (e.g. `ApplicationReconciler`
and `DatabaseReconciler`, owned by Workloads and implemented by the
Deployment Engine domain service):

```
interface Reconciler {
  Observe()      // read current infrastructure state via a Provider
  Diff()         // compare observed state against spec
  Plan()         // determine what actuation would close the diff
  Apply()        // execute the plan through a Provider — the only
                 // step that touches actual infrastructure
  Verify()       // confirm the applied change took effect
  UpdateStatus() // produce status.conditions and driftStatus
}
```

Resource Manager's role is calling `Observe → Diff → Plan → Apply →
Verify` in order, handling retry/backoff between steps (Section 11),
and persisting whatever `UpdateStatus()` produces. It never substitutes
its own logic for any of these steps — that would be exactly the
"decide how to reconcile a specific kind" responsibility Section 3
explicitly excludes.

**Conditions ownership, stated precisely:** for reconcilable kinds, the
kind-specific Reconciler's `UpdateStatus()` **produces** the content of
`status.conditions` (it knows what "Healthy" or "Scaling" means for an
Application; Resource Manager doesn't). Resource Manager **stores** what
it's given — authorship and storage are deliberately different
responsibilities, per Section 3's table. For non-reconcilable kinds with
no Reconciler, Resource Manager may set only the generic `phase`-derived
conditions, nothing kind-specific.

### Management mode transitions (fulfilling the Core Resource Model's deferral)

The Core Resource Model (Section 5) explicitly deferred the full
mechanics of `managementMode` transitions to this document:

**`DetachResource`** (`platform-managed → expert-managed`): Resource
Manager stops actuating changes on the target — no further reconciliation
writes to infrastructure — but continues observing it for drift purposes
(`driftStatus` is still computed, informationally only). The Resource
keeps its identity, RBAC, audit trail, and events; only the "NEXUS
controls your infrastructure" guarantee is withdrawn. Requires an
explicit confirmation input; the UX Specification document owns how that
confirmation is presented, not this one.

**`AdoptResource`** (`observed-only → platform-managed`): requires (1) a
successful live-state read via the resolved Deployment Provider, (2)
capturing that live state as the new baseline `spec` — a one-time
snapshot-to-spec import, so future reconciliation compares against
something real instead of a fabricated empty spec, (3) emitting
`ResourceAdopted`. If live state can't be read, the Action fails outright
rather than adopting blind against an assumption. This is why
`AdoptResource` is long-running (Section 5) — the live-state read is not
guaranteed to be fast.

Both are ordinary Platform Actions (per `CONTROL_PLANE_SPEC.md`)
targeting an existing Resource, Medium risk tier — changing management
guarantees is meaningful but not destructive.

## 10. External Dependencies

- **Deployment/Capability Providers** — to observe and actuate
  infrastructure for reconcilable kinds. Reconciliation must handle
  Provider unavailability with backoff (Section 11), never block
  indefinitely.
- **Platform Control Plane** — trusts its authorization decisions;
  Resource Manager does not independently re-verify RBAC (Section 3),
  but does verify the request carries a valid, already-authorized claim
  (Section 12 — defense in depth, not blind trust in network position).
- **Durable Event Bus** (System Architecture, Section 7.1) — to publish
  lifecycle events.

## 11. Failure Modes

| Failure | Behavior |
|---|---|
| Provider unreachable during reconciliation | Retry with backoff; `status.conditions` reflects `Reconciling`; `driftStatus` becomes `unknown` rather than silently staying `in-sync`. |
| Concurrent write conflict | `409 RESOURCE_VERSION_CONFLICT` (API Standards, Section 4) — caller re-reads and retries. |
| Commit succeeds, event publish fails | Prevented by the transactional-outbox requirement (Section 8) — not an accepted failure mode, a designed-around one. |
| Reconciliation worker crash | Self-healing by construction (System Architecture, Section 4) — restart resumes comparing `spec` to `status` from persisted state. |
| `AdoptResource` can't read live state | Action fails synchronously (well, the Operation reaches `Failed`) — never adopts against an assumed/fabricated state. |

## 12. Security

Resource Manager sits behind the Platform Control Plane's trust
boundary — it must verify every incoming request carries a valid,
already-authorized claim (not just trust its network position, e.g. "if
it reached me, it must be authorized"), since defense-in-depth matters
more here than almost anywhere else in the platform: this is the one
service nearly everything else depends on. Enforcing base-envelope
immutability (`organizationId` can never change) is itself a security
property, not just a data-integrity one — it's what prevents a
cross-tenant reassignment attack via a crafted update request.

## 13. Performance

Reconciliation workers shard by `resourceId` (or `organizationId` for
coarser sharding, System Architecture Section 5) so unrelated Resources'
reconciliation loops never contend. Read-heavy `Get`/`List` scale via
read replicas. The real constraint is the write path: single-aggregate
transactions (DDD, Section 6) mean write scaling is per-shard, not
global — this is an accepted property of the architecture, not a defect
to engineer away.

## 14. Service Invariants

Properties that must always hold for Resource Manager specifically,
checked the same mechanical way as System Architecture's platform-wide
runtime invariants:

1. A Resource always has exactly one owning context (DDD, Section 3) —
   never zero, never shared.
2. A Resource never changes tenant — `organizationId` is immutable for
   its entire lifetime (Core Resource Model, Section 8).
3. Every mutation increments `resourceVersion` — no exceptions, no silent
   writes.
4. Every mutation emits at least one event (Section 8's transactional-
   outbox requirement is what makes this actually true, not aspirational).
5. `status` never changes `spec` — observed state cannot silently rewrite
   desired state.
6. `spec` is never derived from `status`, **except during
   `AdoptResource`** — the one explicit, named exception (Section 9),
   not a general capability.
7. Reconciliation is deterministic — the same `spec` plus the same
   observed state always produces the same `Plan()`.
8. Only one reconciliation loop per Resource runs concurrently — no
   double-actuation race between two workers reconciling the same
   Resource at once.

## 15. Future Extensions

- `resourceVersion` vs. `schemaVersion` split (Core Resource Model,
  Section 9) — still deferred, still not urgent.
- Relationship-as-first-class-object modeling — belongs to the Resource
  Graph document, not here.
- A formal `PARTIALLY-ADOPTED` intermediate state for `AdoptResource`,
  if live-state reads for complex kinds turn out to need multiple steps
  — not designed now; today's model assumes one atomic read.

**Watch-item, not a decision:** Resource Manager currently owns four
generic primitives (`UpdateResource`, `ArchiveResource`,
`DetachResource`, `AdoptResource`). If future Services-tier documents
keep needing new ones in this style (`CloneResource`, `MoveResource`,
`RestoreResource`, `ExportResource`, `ImportResource`...), that's a
signal this service may be evolving from "persistence and
reconciliation" into a broader "Resource Lifecycle" identity — not
necessarily wrong, but worth naming *if* it happens rather than letting
the primitive list grow unremarked into a catch-all. Not there yet with
four.

---
