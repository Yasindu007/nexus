# NEXUS — Platform Blueprint

**Layer:** Design (not frozen — builds on Foundation v1.0, Core Resource
Model, and the Vertical Slice Milestone)

> This document doesn't re-argue architecture. It answers one question,
> service by service: **which of the Vertical Slice's 10 steps does this
> service participate in, and what exactly does it own?** A service with
> no clear ownership and no step it participates in doesn't belong here
> yet — that's a signal it's speculative, not foundational.

---

## 0. What NEXUS's control plane actually is

Earlier framing described NEXUS as "a local Azure Portal," then softened
that to drawing inspiration from Azure/Backstage/Rancher/Crossplane
(AKB, Section 1). After the Vertical Slice, a more precise identity is
available and worth stating plainly:

**NEXUS is an AI-native Application Platform whose current
implementation target happens to be Kubernetes.** Azure and the others
are no longer the architecture being copied — they were useful reference
points during design. What follows describes NEXUS's own control plane
on its own terms.

### Runtime layering

The Action API isn't a service alongside the others below — it's
horizontal middleware every interface and every service routes through.
Drawn as layers rather than a list:

```
Interfaces      Dashboard · CLI · AI · REST
────────────────────────────────────────────
Control Plane   Action API · Policy Engine · Audit
────────────────────────────────────────────
Core Platform   Resource Manager · Deployment Engine · Configuration &
                 Secrets · Identity · Resource Graph · Marketplace ·
                 Observability · Incident Engine · AI Platform
────────────────────────────────────────────
Providers       Deployment · Identity · Storage · Secrets · Notification
────────────────────────────────────────────
Infrastructure  Kubernetes · Vault · OpenSearch · Harbor · MinIO ·
                 Prometheus · Grafana · WSO2
────────────────────────────────────────────
Hardware / Hosting
```

Every Interface calls into the Control Plane; the Control Plane resolves
policy and audits, then dispatches into whichever Core Platform service
owns the target Resource; Core Platform services act through Providers,
which talk to actual Infrastructure. Nothing skips a layer.

### Service communication rules

Three interaction types, each with exactly one rule — every service
contract in Section 2 conforms to this:

**Commands — always synchronous.**
`Interface → Action API → owning service`. A Platform Action invocation
blocks until the owning service accepts or rejects it (D-019). This is
what makes "AI invokable, CLI invokable, Dashboard invokable" (D-002)
actually equivalent — all three get the same synchronous accept/reject,
never a fire-and-forget.

**State propagation — always asynchronous.**
`Owning service → domain event → event bus → subscribing service(s)`.
Once a command succeeds, the resulting change propagates via events
(D-008) — never via a subscribing service calling back into the owning
service synchronously. This is what keeps, e.g., Configuration & Secrets
Service and Deployment Engine decoupled: neither blocks waiting on the
other.

**Queries — read-only, no side effects.**
`Client → owning service` (authoritative reads) or `Client → Resource
Graph Service` (relationship reads). Queries never trigger a Platform
Action and never produce an event.

**The one rule to remember:** commands are synchronous, state
propagation is asynchronous, queries are read-only. Nothing in this
document has one service calling another's business logic directly and
synchronously, except through the Action API.

---

## 1. Bounded contexts (superseded by `DDD.md`)

This section originally previewed likely bounded contexts before formal
DDD analysis. That analysis is now done, and it changed one conclusion:
**Deployment is not its own bounded context** — Deployment Engine owns
no aggregate (Section 2, below), so it's a domain service inside the
Workloads context, not a peer context. See `DDD.md` for the full
analysis, subdomain classification, and context map — treat that
document as authoritative over this list:

**Identity · Tenancy · Workloads (Applications, Databases) ·
Configuration & Secrets · Marketplace · Incidents · AI**

(Resource Manager, Action API, Resource Graph, and Observability are
generic infrastructure shared across all of the above, not bounded
contexts themselves — also per `DDD.md`, Section 5.)

---

## 2. Service contracts

Each service below is defined by: **Responsibility**, **Owns**
(Resources it's the system of record for), **Reads** (Resources it
consumes but doesn't own), **Platform Actions** it defines, **Events
Published**, **Events Consumed**, **Dependencies**, and **Vertical Slice
steps** it participates in.

### Identity Service
- **Responsibility:** Authenticates identities; manages Identity
  Provider configuration per Organization (D-017).
- **Owns:** Identity Provider, stable internal `userId` records.
- **Reads:** Organization (to resolve which Identity Provider applies).
- **Platform Actions:** `ConfigureIdentityProvider`, `FederateIdentityProvider`.
- **Publishes:** `UserAuthenticated`, `IdentityProviderConfigured`.
- **Consumes:** `OrganizationCreated`.
- **Dependencies:** None (foundational — nothing authenticates without it).
- **Vertical Slice steps:** 1 (implicitly — Organization creation
  requires a resolvable identity for `createdBy`).

### Resource Manager
- **Responsibility:** System of record for the Resource envelope
  (Core Resource Model) across all kinds; runs the reconciliation loop
  that diffs `spec` against `status` and drives infrastructure toward
  desired state (D-009); detects and surfaces drift (D-001).
- **Owns:** Organization, Team, Project, Environment (directly); the
  canonical `spec`/`status`/`metadata` record for every other kind
  (co-owned with the service that defines that kind's business logic).
- **Reads:** Everything — it's the substrate every other service's
  Resources are stored through.
- **Platform Actions:** `CreateOrganization`, `CreateProject`,
  `CreateEnvironment`, plus generic `UpdateResource`/`ArchiveResource`
  entry points other services build kind-specific Actions on top of.
- **Publishes:** The automatic `<Kind>Created`/`Updated`/`Deleted`/
  `Archived` events (Core Resource Model, Section 5.2) for every kind.
- **Consumes:** Reconciliation-relevant events from Deployment Providers
  (live infrastructure state changes) to detect drift.
- **Dependencies:** Identity Service (for `createdBy`/`ownerId`
  resolution), Action API (nothing mutates a Resource except through it).
- **Vertical Slice steps:** 1, 2, 3, 4, 5, 8 — the reconciliation loop is
  what makes Step 8 ("deploy successfully") actually resolve.

### Platform Control Plane (superseded by `CONTROL_PLANE_SPEC.md`)
- **Responsibility:** The horizontal middleware every Interface and
  every Core Platform service routes through — not a vertical service
  itself (see Runtime Layering, Section 0). What was originally called
  "Action API & Policy Engine" is now formally the **Platform Control
  Plane** — NEXUS's equivalent of Azure Resource Manager or the
  Kubernetes API Server — with Action API, Policy Engine, Operation
  Tracker (D-021), and Audit Log as its named internal subsystems. Full
  specification lives in `CONTROL_PLANE_SPEC.md`; treat that document as
  authoritative over this summary.
- **Owns:** Role, Role Assignment, Platform Action definitions, audit
  records, Operation records (D-021).
- **Reads:** The Resource being acted on (to resolve scope for RBAC —
  Core Resource Model, Section 7).
- **Platform Actions:** N/A — this is the mechanism other services'
  Actions are invoked through, not a Resource owner with its own
  business actions.
- **Publishes:** Nothing directly — publishing is delegated to whichever
  service's Action executed. Also publishes `OperationUpdated` for
  long-running Actions (D-021).
- **Consumes:** Nothing — it's upstream of everything else.
- **Dependencies:** Identity Service (caller identity), Resource Manager
  (scope resolution).
- **Vertical Slice steps:** All 10 — every action in the mapping table
  passes through here first.
- **Future direction (not urgent, not decided):** Policy resolution is a
  candidate to become its own pluggable Provider eventually (RBAC today;
  ABAC, OPA, or custom policy engines later), consistent with the
  Provider pattern already used for Deployment/Identity/Capability. Not
  needed for v0.1 — noted so it isn't forgotten once policy needs
  outgrow a single hardcoded engine.

### Configuration & Secrets Service
- **Responsibility:** Owns configuration and secret material; exposes it
  to Applications purely by reference (D-007, D-020).
- **Owns:** Secret, Certificate, Configuration Pack, Configuration
  Profile.
- **Reads:** Application, Environment (to know what needs configuration
  injected and when).
- **Platform Actions:** `CreateSecret`, `RotateSecret`,
  `CreateConfigurationPack`, `IssueCertificate`, `RenewCertificate`,
  `ApplyConfigurationProfile`.
- **Publishes:** `SecretCreated`, `SecretRotated`, `ConfigPackCreated`,
  `ConfigPackUpdated`, `CertificateIssued`, `CertificateRenewed`.
- **Consumes:** `ApplicationCreated`, `ApplicationDeleted` (to know when
  configuration bindings need to be created or cleaned up).
- **Dependencies:** Resource Manager (envelope), a backend secret-storage
  Provider (Kubernetes Secrets / Vault — D-020).
- **Vertical Slice steps:** 6, 7 — and it's a dependency of Step 8, since
  the Deployment Engine can't inject what this service hasn't resolved.

### Deployment Engine
- **Responsibility:** Realizes an Application's (or Database's) desired
  state into actual infrastructure, through a Deployment Provider
  (D-004, D-009). Handles source ingestion (Git/OCI/Helm/YAML, D-011).
- **Owns:** Nothing at the Resource level — it acts *on* Application and
  Database `spec`, producing the underlying infrastructure objects
  (which are not themselves NEXUS Resources unless imported, D-011).
- **Reads:** Application, Database, Configuration Pack (to know what to
  inject), Placement Policy (to know which Deployment Provider to use).
- **Platform Actions:** `DeployApplication`, `CreateDatabase`,
  `ScaleApplication`, `RestartApplication`, `RollbackDeployment`.
- **Publishes:** `DeploymentStarted`, `DeploymentSucceeded`,
  `DeploymentFailed`, `ScalingStarted`.
- **Consumes:** `ConfigPackUpdated`, `SecretRotated` (to know when a
  running Application needs its injected configuration refreshed).
- **Dependencies:** Resource Manager, Configuration & Secrets Service, a
  Deployment Provider implementation (shared-namespace K8s, for the
  slice).
- **Vertical Slice steps:** 4, 8.

### Resource Graph Service
- **Responsibility:** Maintains and serves queries over the relationship
  graph between all Resources (D-018).
- **Owns:** Edges only — the relationships themselves. It never owns the
  Resources (nodes) it connects; those remain owned by their respective
  services (Resource Manager, Configuration & Secrets Service, etc.).
  Stated explicitly because it's an easy line to blur once the Graph
  starts serving most read queries in practice.
- **Reads:** Every Resource's `metadata` (for containment) and `spec`
  (for reference relationships) to build edges.
- **Platform Actions:** `GetResourceGraph`, `GetResourceRelationships`
  (both read-only).
- **Publishes:** Nothing (a query surface, not a source of change).
- **Consumes:** Every `<Kind>Created`/`Updated`/`Deleted` event, to keep
  edges current.
- **Dependencies:** Resource Manager (source of truth for what to graph).
- **Vertical Slice steps:** 9.

### Capability Registry
- **Responsibility:** Tracks installed Capability Providers and the
  Capabilities they've registered (D-013), so other services can
  discover what's available.
- **Owns:** Capability Provider, Deployment Provider, Identity Provider,
  Placement Policy registrations (these are all Capability Provider
  *kinds*, D-013/D-017).
- **Reads:** Nothing beyond its own registrations.
- **Platform Actions:** `InstallCapabilityProvider`,
  `EnableCapability`, `DisableCapability`.
- **Publishes:** `CapabilityProviderInstalled`, `CapabilityEnabled`.
- **Consumes:** Nothing.
- **Dependencies:** None.
- **Vertical Slice steps:** None directly — the slice uses exactly one
  pre-registered Deployment Provider and one Database capability, so
  registration isn't exercised. Still structurally required: it's *why*
  the slice only needed one of each.

### Marketplace Service
- **Responsibility:** Catalog and installation of Marketplace Items
  (D-010) — Infrastructure Services, Business Modules, Complete
  Applications, Capability Providers.
- **Owns:** Marketplace Item (catalog listings), Installation records.
- **Reads:** Whatever Resources an installation produces (to link them
  back to their originating Installation, per D-010's "produced-by"
  relationship).
- **Platform Actions:** `PublishMarketplaceItem`, `InstallMarketplaceItem`,
  `UninstallMarketplaceItem`.
- **Publishes:** `MarketplaceItemInstalled`, `MarketplaceItemUninstalled`.
- **Consumes:** Nothing.
- **Dependencies:** Resource Manager, Deployment Engine, Configuration &
  Secrets Service (an installed item can produce Applications, Databases,
  and Secrets simultaneously).
- **Vertical Slice steps:** None — explicitly cut from v0.1 (Vertical
  Slice, Section 4). `CreateDatabase` bypasses Marketplace entirely for
  the slice.

### Observability Service
- **Responsibility:** Aggregates metrics, logs, and traces from every
  managed Resource (Observable by Default principle).
- **Owns:** Nothing at the Resource level — it's a read/aggregation
  layer over infrastructure telemetry.
- **Reads:** Application, Database (and their underlying infrastructure,
  via the Deployment Provider).
- **Platform Actions:** None — `GetLogs`/`GetMetrics`/`GetEvents` are
  read-only Queries (API Standards, Section 0), not Platform Actions.
  Corrected from this entry's original wording, written before that
  distinction was formalized.
- **Publishes:** Nothing (raw telemetry isn't modeled as domain events).
- **Consumes:** `DeploymentStarted`/`Succeeded`/`Failed` (to correlate
  telemetry with deployment lifecycle).
- **Dependencies:** Deployment Provider (source of raw telemetry).
- **Vertical Slice steps:** 10 — `GetLogs`/`GetEvents` are exactly what
  the AI diagnosis step calls.

### Incident Engine
- **Responsibility:** Correlates events into Incidents requiring
  attention; manages Incident lifecycle.
- **Owns:** Incident.
- **Reads:** Any Resource referenced by an Incident (via the Resource
  Graph).
- **Platform Actions:** `AcknowledgeIncident`, `ResolveIncident`.
- **Publishes:** `IncidentOpened`, `IncidentAcknowledged`,
  `IncidentResolved`.
- **Consumes:** `DeploymentFailed`, drift-detection events from Resource
  Manager, alert thresholds from Observability.
- **Dependencies:** Observability, Resource Manager, Resource Graph.
- **Vertical Slice steps:** None — explicitly cut (Vertical Slice,
  Section 4). Step 10's failure is diagnosed directly by the AI querying
  status/logs, not via a formal Incident.

### AI Platform
- **Responsibility:** Provides the AI Agent identity and reasoning layer
  that invokes Platform Actions exactly like Dashboard/CLI (D-002),
  bound by policy (D-012) and the Ground Truth Hierarchy principle.
- **Owns:** AI Agent.
- **Reads:** Everything it has RBAC/policy permission to read — for the
  slice, specifically Application `status`/`conditions`, logs, and
  events.
- **Platform Actions:** None of its own — it invokes other services'
  Actions under its own `aiAgentId` identity.
- **Publishes:** Nothing directly (publishing happens via whichever
  Action it invoked).
- **Consumes:** Whatever it's subscribed to for proactive
  recommend-tier behavior (out of scope for the slice, which only
  exercises reactive queries).
- **Dependencies:** Platform Control Plane (for policy-checked
  invocation), Observability and Resource Graph (for Ground Truth
  queries).
- **Vertical Slice steps:** 10.
- **Note for its future design document:** what's specified here is
  deliberately thin — an identity plus a policy binding. When the AI
  Platform gets its own design document, expect it to decompose into
  internal pieces (a gateway, an LLM provider abstraction, a planner, a
  tool executor, context-building, memory) — this Blueprint entry is a
  façade over that eventual internal structure, not a claim that it'll
  stay this simple. Not designing that decomposition now; nothing here
  requires it yet.

### Notification Service
- **Responsibility:** Dispatches notifications through Notification
  Capability Providers (D-013) in response to domain events.
- **Owns:** Nothing at the Resource level — a dispatch layer.
- **Reads:** Nothing beyond the event payload it's dispatching.
- **Platform Actions:** None (purely event-driven, no direct invocation).
- **Publishes:** `NotificationSent`.
- **Consumes:** `IncidentOpened`, `DeploymentFailed`, `SecretRotated`
  (configurable per Organization), and `AlertTriggered` — but only where
  `severity: Critical` — for an instant page that runs in parallel with,
  not instead of, Incident Engine's normal correlation path
  (`OBSERVABILITY.md`, Section 10a).
- **Dependencies:** Capability Registry (for the Notification Provider
  to dispatch through).
- **Vertical Slice steps:** None — not exercised by the slice.

---

### Infrastructure Provisioning
- **Responsibility:** Provisions and deprovisions compute substrate
  (Cluster, Virtual Machine) via the Infrastructure Provisioning
  Provider Contract (D-022) — the layer below Deployment Provider that
  actually creates what Deployment Provider then operates against. Full
  specification in `INFRASTRUCTURE_PROVISIONING.md`.
- **Owns:** Cluster, Virtual Machine.
- **Reads:** Placement Policy (to resolve which Provisioning Provider to
  use).
- **Platform Actions:** `ProvisionCluster`, `ResizeCluster`,
  `DeprovisionCluster`, `ProvisionVirtualMachine`,
  `ResizeVirtualMachine`, `DeprovisionVirtualMachine`.
- **Publishes:** Automatic `Cluster`/`VirtualMachine` lifecycle events.
- **Consumes:** Nothing — triggered by direct invocation, not events.
- **Dependencies:** An Infrastructure Provisioning Provider
  implementation, Resource Manager, Configuration & Secrets Service
  (provisioning credentials).
- **Vertical Slice steps:** None — the original Vertical Slice assumed
  a pre-existing cluster (its own Section 4 cut list). This service is
  additive scope beyond that milestone, not a revision of it.

---

| Step | Services participating |
|---|---|
| 1. Create Org | Resource Manager, Identity Service, Action API |
| 2. Create Project | Resource Manager, Action API |
| 3. Create Environment | Resource Manager, Action API |
| 4. Deploy app | Deployment Engine, Resource Manager, Action API |
| 5. Provision DB | Deployment Engine, Resource Manager, Action API |
| 6. Create Config Pack | Configuration & Secrets Service, Action API |
| 7. Inject Secrets | Configuration & Secrets Service, Action API |
| 8. Reconcile | Resource Manager, Deployment Engine, Configuration & Secrets Service |
| 9. Graph query | Resource Graph Service |
| 10. AI diagnosis | AI Platform, Observability, Action API |

Every service in Section 2 either appears in this table or is explicitly
named as cut for v0.1 (Capability Registry, Marketplace, Incident
Engine, Notification Service, **Infrastructure Provisioning** — added
after the original Vertical Slice was written, D-022) with a stated
reason. No service exists in this Blueprint without one or the other —
that's deliberate: it's the test for whether a service belongs in this
document yet at all.

## 3.1 Future candidate, deliberately not added: Workflow Engine

A service that would orchestrate multi-step reactions to events —
e.g. `ApplicationCreated` → auto-provision its Database → apply a
Configuration Pack → deploy → notify Slack — without that logic being
AI reasoning or hardcoded into any single service. This is a real,
plausible future service, but it has no role in the Vertical Slice and
no clear ownership boundary yet (would it own the workflow definitions?
Would triggering still go through the Action API?). Per the same
standard applied throughout this Blueprint: no ownership boundary and no
validated role yet means it doesn't get added — named here so it isn't
forgotten, not because it's ready.

## 3.2 Future candidate, deliberately not added: SERVICE_INTERACTION_GUIDE.md

A short (4–5 page) cross-cutting document collecting the interaction
rules already scattered across this Blueprint, `DDD.md`,
`RESOURCE_MANAGER.md`, and `SYSTEM_ARCHITECTURE.md` into one place —
may Service A write Service B's datastore (no), how does it request
work (Platform Action or event), when can services call each other
synchronously (queries only), who owns retries (caller) vs. idempotency
(callee) vs. reconciliation (the owning service). Genuinely useful as a
quick-reference once enough Services-tier documents exist to make
cross-referencing tedious — not needed yet, since there are currently
only two Services-tier documents to reference. Named here, same
treatment as Workflow Engine above.

---

## 4. What this Blueprint deliberately does not do

- Does not pick concrete technologies (control-plane language,
  database, message broker, graph storage) — those remain open per the
  AKB's Section 8 note, to be decided once this shape is validated
  against the slice.
- Does not define per-Resource `spec` schemas in full — that's each
  owning service's own design document.
- Does not resolve bounded-context boundaries formally — Section 1 is
  explicitly a preview for the DDD document, not a decision.

---