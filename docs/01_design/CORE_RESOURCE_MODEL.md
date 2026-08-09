# NEXUS — Core Resource Model

**Layer:** Design (not frozen — builds on Foundation v1.0)
**Depends on:** `ARCHITECTURAL_PRINCIPLES.md`, `DECISION_LOG.md` (D-001–
D-020), `GLOSSARY.md`

> This document does not invent concepts. Every kind, field, and rule
> below implements something already named in the Glossary or Decision
> Log. Two gaps were found while drafting this (`Secret`, `Database`)
> and were added to the Glossary first, per the Architecture Review
> Checklist — see the note at the top of that file's changelog.

---

## 1. Purpose

Defines the concrete, implementable shape of "Resource" (D-006): the
exact fields every Resource kind carries, how kinds relate to each
other, how their lifecycle states work, and the validation rules that
keep the whole catalog consistent. Every service built after this
(Resource Manager, Deployment Engine, API layer) implements *against*
this document rather than each inventing its own object shape.

**Non-negotiable constraint:** every Resource kind inherits the base
envelope (Section 2) in full. Specialization is additive only — a kind
may add fields inside its own `spec` or `status`, but no kind may
redefine or remove a base field. This is what makes D-006 ("Everything
is a Resource") actually enforceable rather than aspirational.

---

## 2. The Base Resource Envelope

Following the desired-state/observed-state split implied by D-009
(NEXUS's own model is authoritative; infrastructure is reconciled toward
it) and D-001 (drift is detected by comparing live state against that
model), every Resource is structured in three parts, not one flat
record.

### 2.1 `metadata` — identity, tenancy, and classification

| Field | Type | Mutable? | Notes |
|---|---|---|---|
| `resourceId` | UUID | No | Platform-generated at creation. Never derived from name or any external identifier (Stable Internal Identity principle). |
| `kind` | enum | No | Which Resource kind this is (Section 3). Fixed at creation. |
| `organizationId` | UUID ref | No | Tenant scope (D-003, D-016). For the `Organization` kind itself, this equals its own `resourceId`. |
| `parentResourceId` | UUID ref | No | The Resource's immediate containing parent (D-024) — e.g. an Environment's parent is its Project. Defaults to `organizationId` for Resources with no finer-grained parent. Narrower than Resource Graph traversal (D-018): a single containment reference for envelope-level concerns (name uniqueness below, RBAC scope-walk), not a general relationship model. |
| `name` | string | Yes | Human display name. Unique within its parent scope, not globally. Never used as a foreign key or identity (Stable Internal Identity principle) — renaming must never break a relationship. |
| `labels` | map<string,string> | Yes | User-defined, searchable metadata (filtering, grouping). |
| `annotations` | map<string,string> | Yes | System/platform metadata, not intended for user search. |
| `managementMode` | enum | Restricted | `platform-managed` \| `expert-managed` \| `observed-only` (D-011). A classification of *how* the Resource is governed — not part of its desired state, which is why it lives in `metadata`, not `spec`. |
| `ownerId` | UUID ref (User or Team) | Yes | Who is accountable for this Resource. |
| `createdBy` / `updatedBy` | UUID ref (User or AI Agent) | System-only | Set by the Platform Action that created/last mutated the Resource (D-019). |
| `createdAt` / `updatedAt` | timestamp | System-only | |
| `resourceVersion` | integer | System-only | Optimistic concurrency token; incremented on every mutation. |

### 2.2 `spec` — desired state

Kind-specific. What the user, AI, or system wants to be true — e.g. an
Application's `spec` holds its source (Git/OCI/Helm/YAML, D-011),
desired replica count, and Configuration Pack references. Kinds with no
meaningful desired state (Organization, Team, Incident) carry a minimal
or empty `spec`. Full per-kind `spec` schemas are defined where each
kind is actually implemented (Resource Manager, Configuration & Secrets
Service, etc.), not exhaustively here.

### 2.3 `status` — observed state

Kind-specific, system-written only — never set directly by a user or AI
Action; only by the Resource Manager's reconciliation loop.

| Field | Type | Notes |
|---|---|---|
| `phase` | enum | Generic lifecycle: `active` \| `suspended` \| `archived` \| `deleted` — the **default vocabulary** most kinds use as-is. A kind whose lifecycle is materially different may define its own `phase` enum instead (Section 3 shows the first real case, `Operation`) rather than forcing a bad fit onto the default four values. |
| `driftStatus` | enum | `in-sync` \| `drifted` \| `unknown` (D-001). `unknown` for kinds never reconciled against live infrastructure (e.g. Organization, Operation). |
| `conditions` | array | Kind-specific granular signals — see Section 5.1. |

**Why the split:** the Resource Manager, Deployment Engine, and AI all
need to reason in terms of "what was asked for" vs. "what's actually
true" — that's the entire premise of D-009 and D-001. Keeping `spec` and
`status` as genuinely separate objects, rather than flags mixed into one
flat record, is what makes reconciliation a well-defined operation: diff
`spec` against `status`, act on the difference.

**What's still deliberately excluded:** `riskTier` and AI-execution
policy (D-012) remain properties of a **Platform Action**, never of a
Resource's `spec` or `status` — worth restating here because it's an
easy line to blur once `spec` starts holding fields like "desired
replica count" that sound action-adjacent.

---

## 3. Resource Kind Registry

| Kind | Parent scope | Canonical ID | `managementMode` relevant? | `driftStatus` relevant? |
|---|---|---|---|---|
| Organization | — (root) | `organizationId` | No (always platform-managed) | No |
| Team | Organization | `teamId` | No | No |
| Project | Organization | `projectId` | No | No |
| Environment | Project | `environmentId` | No | No |
| Application | Environment | `applicationId` | **Yes** — the primary case D-011 exists for | **Yes** |
| Database | Environment | `databaseId` | Yes (can be Expert-Managed if provisioned outside NEXUS) | Yes |
| Secret | Organization or Project | `secretId` | No | No (backend-provider concern) |
| Certificate | Organization or Project | `certificateId` | No | Yes (renewal drift is meaningful) |
| Configuration Pack | Organization | `configPackId` | No | No |
| Configuration Profile | Environment | `configProfileId` | No | No |
| Marketplace Item | Platform-global (catalog) | `marketplaceItemId` | N/A (a listing, not a deployed instance) | No |
| — *installation of one* | Organization/Project | `installationId` | Inherits from what it produced | Inherits |
| Capability Provider | Organization or platform-global | `capabilityProviderId` | No | No |
| Deployment Provider | Platform-global | `deploymentProviderId` | No | No |
| Identity Provider | Organization | `identityProviderId` | No | No |
| Placement Policy | Organization or platform-global | `placementPolicyId` | No | No |
| Incident | Organization/Project/Environment (via referenced Resources) | `incidentId` | No | No |
| AI Agent | Organization | `aiAgentId` | No | No |
| Role / Role Assignment | Organization/Team/Project/Environment | `roleId` / `roleAssignmentId` | No | No |
| Operation | Platform Control Plane (cross-cutting — tracks an Action against any kind) | `operationId` | No | No — see Section 3.1, `driftStatus` doesn't apply |
| Cluster | Infrastructure Provisioning (platform-level or Organization-scoped) | `clusterId` | No (not applicable — a provisioning target, not a managed workload) | **Yes** — node drift is meaningful (D-022) |
| Virtual Machine | Infrastructure Provisioning | `virtualMachineId` | No | **Yes** — same reasoning as Cluster |
| Alert Rule | Observability | `alertRuleId` | No | No — evaluated, not reconciled |

Note on **Marketplace Item vs. installation**: per D-010's clarification,
the catalog listing (`marketplaceItemId`) is platform-global and not
tenant-scoped; installing it creates an `installationId` plus whatever
Resources the install produces (an Application, a Database, a Secret —
each independently governed by this same registry).

### 3.1 Worked example: does `Operation` actually fit the envelope?

D-021 decided `Operation` should be a Resource kind rather than a
parallel object model. Sketching it against Sections 2–3 to check that
claim, rather than just asserting it:

```
metadata:
  resourceId: <operationId>
  kind: Operation
  organizationId: <inherited from the target Resource's tenant scope>
  managementMode: n/a — this classification governs infrastructure
    governance (D-011) and doesn't mean anything for a tracking record
spec:                        # set once at creation, effectively immutable
  actionType: DeployApplication
  actionId: <the invocation being tracked>
  targetResourceIds: [<applicationId>]
  cancellable: true
status:
  phase: Running             # NOT the generic active|suspended|archived|deleted
  progressPercent: 60
  conditions: [...]
  result: null                # populated on terminal phases
  driftStatus: unknown        # never reconciled against infrastructure — always unknown
```

**The finding:** `metadata` and `spec` fit cleanly. `status.driftStatus`
fits cleanly (it's simply always `unknown`, a case Section 2.3 already
allowed for). **`status.phase` does not fit cleanly** — D-021's own
lifecycle (`Pending → Running → Succeeded | Failed | Cancelled |
TimedOut`) has no honest mapping onto the generic `active | suspended |
archived | deleted` vocabulary. Forcing one on ("Running → active",
"Succeeded → archived"?) would be lossy and confusing.

**Resolution:** Section 2.3 is amended (above) so `phase`'s default
four-value vocabulary is exactly that — a default, not a universal
constraint. `Operation` defines its own `phase` enum instead. This is
the outcome the exercise was for: the envelope mostly held, one part
didn't, and now that's fixed at the modeling stage instead of being
discovered mid-implementation. It also sets the precedent for the next
kind that doesn't fit the default cleanly — define its own `phase`
vocabulary, don't force the fit.

**Ownership:** per the Platform Control Plane's role (`CONTROL_PLANE_SPEC.md`),
it owns `Operation` the same way Workloads owns `Application` — this
was the ownership question D-021 left implicit and this exercise makes
explicit.

---

## 4. Relationship types

Three distinct relationship kinds appear in the registry above — worth
naming precisely, since the Resource Graph (D-018) needs to distinguish
them:

1. **Containment** — strict, single-parent, cascades on delete-intent
   (with confirmation). `Organization → Team/Project`, `Project →
   Environment`, `Environment → Application/Database`.
2. **Reference** — a Resource points to another by ID without owning its
   lifecycle. `Application → Configuration Pack`, `Configuration Pack →
   Secret`, `Application → Database`.
3. **Produced-by** — one Resource's installation/creation produces
   others, which then become independently managed (D-010's Marketplace
   clarification). `Marketplace Item installation → Application,
   Database, Secret`.

Containment relationships determine tenant scoping and cascading
archival. Reference and produced-by relationships are what the Resource
Graph (D-018) primarily exists to make queryable (impact analysis:
"what breaks if I delete this Secret" walks *reference* edges backward).

---

## 5. Lifecycle state machines

**Generic `status.phase` (all kinds):**
```
active ⇄ suspended → archived → deleted
```
Transitions happen only via Platform Actions (D-019); nothing edits
`status` directly — only the Resource Manager's reconciliation loop
writes it.

**`status.driftStatus` (reconciled kinds — Application, Database, Certificate):**
```
in-sync ⇄ drifted
```
A resource enters `drifted` when live infrastructure diverges from
NEXUS's last-applied desired state (D-001). It leaves `drifted` either
by reconciliation (NEXUS re-applies its model) or by explicit
acceptance (the user tells NEXUS the live state is now authoritative —
itself a Platform Action, auditable like any other).

**`metadata.managementMode` (Application, Database):**
```
platform-managed  ──(explicit "detach" Action)──>  expert-managed
observed-only     ──(explicit "adopt" Action)───>  platform-managed
```
Both transitions are one-directional user choices, not automatic —
consistent with D-011's requirement that reduced guarantees be visible
and intentional, never silently entered. (The "adopt" Action is
mentioned here as a natural consequence of D-011 but its full mechanics
belong to the Resource Manager design document, not this one.)

### 5.1 Conditions (`status.conditions[]`)

`status.phase` is deliberately coarse (four values, shared by every
kind). Finer-grained, kind-specific signals live in `status.conditions`
instead of multiplying `phase` values — each condition is:

```
{ type, status: True|False|Unknown, reason, message, lastTransitionTime }
```

Example condition `type`s a kind may define: `Ready`, `Healthy`,
`Reconciling`, `Drifted`, `Scaling`, `Updating`. Which conditions a given
kind emits is defined where that kind is implemented — this document
only establishes the shape, not the full per-kind condition catalog.

### 5.2 Automatic lifecycle events

Every Resource kind automatically emits `<Kind>Created`, `<Kind>Updated`,
`<Kind>Deleted`, and `<Kind>Archived` domain events (extending D-008's
naming convention, e.g. `ApplicationCreated`), without each service
having to wire this up individually. Kind-specific Platform Actions emit
their own additional events on top of these (`DeploymentStarted`,
`DeploymentSucceeded`, etc.) — the automatic lifecycle events aren't a
replacement for those, they're the floor every kind gets for free.

---

## 6. Ownership & tenant scoping

- Every Resource except `Organization` itself carries a required,
  immutable `organizationId`. There is no cross-organization Resource
  (D-016) — moving a Resource to a different Organization means
  recreating it, not reassigning a field.
- `ownerId` (a User or Team) is about accountability, not tenancy — it
  can change without violating tenant scoping, as long as the new owner
  is within the same Organization.
- Platform-global kinds (Marketplace Item catalog listings, some
  Deployment/Placement Policy definitions) have no `organizationId` —
  they're shared platform configuration, not tenant data. Their
  *installations*/*assignments* are tenant-scoped.

---

## 7. RBAC scope resolution

A Role Assignment binds `(identity × role × scope)`, where scope is one
of: Organization, Team, Project, Environment, or a specific Resource.

**Resolution rule:** when checking whether an identity can invoke a
Platform Action on a Resource, the Policy Engine walks from the specific
Resource upward — Resource → Environment → Project → Organization — and
applies the **most specific explicit grant found**. Broader scopes act
as inherited defaults; they don't override a more specific grant, and
they don't require re-stating a permission at every level.

This is the same resolution path D-012 (Policy-Based AI Autonomy) uses
when the caller is an AI Agent instead of a human — one policy engine,
one resolution algorithm, per D-002's Interface Parity.

---

## 8. Validation rules

- `resourceId`, `kind`, and `organizationId` are immutable after
  creation. No Platform Action may modify them.
- `name` must be unique within its immediate parent scope (e.g. two
  Applications in the same Environment can't share a name), but is
  never treated as an identifier anywhere else in the system.
- A `managementMode` transition to `expert-managed` requires an explicit
  confirming Action — never a side effect of another operation.
- No direct writes to the Resource store bypassing the Action layer
  (D-019) are valid, full stop — this is enforced at the data-access
  layer, not just by convention.
- A Resource in `deleted` status is excluded from the Resource Graph's
  active queries but retained (per Observable by Default / audit
  requirements) rather than hard-deleted immediately; hard-deletion
  policy (retention period) is an Infrastructure/Security document
  concern, not decided here.

---

## 9. Deliberately deferred to later Design documents

- Exact Resource Graph storage engine (graph DB vs. relational edges) —
  System Architecture.
- Full mechanics of the "detach"/"adopt" `managementMode` Actions —
  Resource Manager.
- Hard-deletion / retention policy — Security.
- Configuration Pack internal schema (what fields a Pack can actually
  bundle) — Configuration & Secrets Service.
- Modeling relationships as first-class objects (`relationshipId`,
  `source`, `target`, `type`) rather than plain references — genuinely
  useful for AI/audit/impact-analysis to reason about relationships
  directly, but belongs in the Resource Graph document, not here.
- Splitting `resourceVersion` (optimistic concurrency) from a
  `schemaVersion` (which version of a kind's schema this instance uses,
  for migrations) — not urgent at this stage; noted so it isn't
  forgotten once migrations become a real concern.

---