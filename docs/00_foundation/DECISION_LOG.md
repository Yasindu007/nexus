# NEXUS — Decision Log

> Every architecture decision that shapes NEXUS lives here. Nothing gets
> silently changed. To revisit a decision, add a new entry that supersedes
> it and explain why — don't edit history.

---

## D-001 — Kubernetes Abstraction Model
**Status:** Accepted

**Decision:** NEXUS abstracts Kubernetes by default. Advanced users get a
scoped, RBAC-gated "escape hatch" down to raw K8s access when they need it.

**Rationale:** Most users shouldn't need to understand Kubernetes to
deploy an application. Power users need trust and direct control when the
abstraction isn't enough.

**Implications:**
- Resource Manager needs (at least) two access tiers: `platform-managed`
  and `raw-access`.
- Every abstracted resource must have a traceable mapping back to its
  underlying K8s object(s) — no black boxes with a trapdoor.
- Advanced-mode access must never allow platform invariants to be
  violated silently. If infrastructure is modified outside NEXUS (e.g.
  someone runs `kubectl delete` directly), the Resource Manager must
  detect the drift and either reconcile it, mark the Application as
  `drifted`, or ask the user which state is authoritative. NEXUS never
  just pretends nothing happened.

---

## D-002 — Interface Parity (Dashboard = AI)
**Status:** Accepted

**Decision:** The Dashboard and the AI chat interface are equally
first-class ways to operate NEXUS. Both are built on top of one internal
action/API layer — neither is a wrapper around the other.

**Rationale:** If the AI just "clicks buttons" behind the scenes, or the
dashboard has features the AI can't reach, the two surfaces drift apart
and one silently becomes second-class.

**Implications:**
- Every capability is implemented as an API-first action *before* any UI
  or AI surface is allowed to consume it.
- No dashboard-only or AI-only actions, ever.
- Every user-triggered change is a named, first-class **Platform Action**
  exposed through the internal Action API (e.g. `DeployApplication`,
  `RestartApplication`, `ScaleApplication`, `RotateSecret`,
  `InstallMarketplaceItem`, `CreateDatabase`, `RollbackDeployment`).
  Dashboard, AI, CLI, and SDKs all invoke these same named actions — none
  of them implement business logic independently.

---

## D-003 — Multi-Tenancy Model
**Status:** Accepted

**Decision:** NEXUS is multi-tenant from day one, supporting both internal
teams and external customers (SaaS-style).

**Rationale:** Retrofitting tenancy into a single-tenant domain model is
expensive and risky. The ambition to eventually serve external customers
justifies the up-front modeling cost now.

**Implications:**
- Domain model requires an `Organization → Team → Project → Environment
  → Application` hierarchy with tenant scoping baked into auth, data
  storage, and observability from the first schema — not retrofitted.
- A leaked cross-tenant log line or metric is a security bug, not a UX
  bug.

**Future review trigger:** revisit introducing a `Workspace` abstraction
between Organization and Project if cross-team collaboration or shared
ownership becomes complex enough to need it. Not needed yet — don't build
it preemptively.

---

## D-004 — Tenant Isolation Strategy
**Status:** Accepted

**Decision:** Hybrid isolation. Namespace-per-tenant on a shared cluster
by default; dedicated cluster-per-tenant as a premium/advanced tier.

**Rationale:** Balances cost efficiency for most tenants against strong
isolation guarantees for tenants who need (and pay for) it.

**Implications:**
- Requires a tiering/plan concept in the domain model from the start,
  even before billing is actually implemented.
- Resource Manager and Deployment Engine must support both isolation
  strategies as pluggable providers, not a hardcoded path.
- Cluster provisioning itself is abstracted behind **Deployment
  Providers** — shared-cluster and dedicated-cluster are two provider
  implementations of the same interface, not two separate platform
  workflows.

---

## D-005 — Application-First Architecture
**Status:** Accepted

**Decision:** NEXUS is an Application Platform, not a Kubernetes
Platform. Infrastructure exists solely to realize the desired state of
an Application. The Application is the primary unit of management.

**Rationale:** Most users think in terms of applications, not
Deployments, ReplicaSets, Services, ConfigMaps, or PersistentVolumes.
Optimizing the domain model around Applications improves usability while
D-001 still preserves full infrastructure control for advanced users.

**Implications:**
- Deployment Engine consumes Application specifications, not raw
  Kubernetes manifests.
- Resource Manager translates Application intent into infrastructure
  resources.
- Kubernetes is an implementation layer, not the domain model.
- UI, AI, CLI, and APIs all operate primarily on Applications.

---

## D-006 — Common Resource Model
**Status:** Accepted

**Decision:** Every first-class object in NEXUS (Organization, Project,
Environment, Application, Database, Secret, Configuration Pack, Storage,
Incident, Marketplace Item, Plugin, Provider, AI Agent, etc.) inherits
from one common `Resource` envelope: a consistent shape for identity,
tenant scope, ownership, labels/metadata, status, and audit trail.

**Rationale:** A shared resource model is what makes uniform RBAC,
auditing, eventing, and API design possible across a large and growing
object catalog — the same principle behind Kubernetes' own
apiVersion/kind/metadata/spec/status envelope, and Azure's ARM resource
model.

**Implications:**
- The Action API, RBAC engine, audit log, and event bus can all operate
  generically on `Resource`, instead of needing bespoke handling per
  object type.
- New object types (new Marketplace item kinds, new Provider types) get
  auditing, RBAC, and eventing "for free" by conforming to the envelope.
- The envelope includes a `managementMode` field (see D-011) and a
  separate `driftStatus` field (see D-001) — these are orthogonal axes,
  not the same concept.

---

## D-007 — Configuration Ownership
**Status:** Accepted

**Decision:** Configuration is platform-owned, not application-owned.
Applications consume configuration and secrets through logical
references managed by the Configuration Service, rather than holding or
managing secrets directly.

**Rationale:** Centralizing configuration ownership is what makes
rotation, auditing, environment promotion, and secret hygiene
enforceable platform-wide instead of ad hoc per application.

**Implications:**
- Configuration Service becomes a required core service, not optional.
- Deployment Engine injects resolved configuration at deploy/runtime
  rather than applications reading raw secrets themselves.
- `RotateSecret` (see D-002) is a platform action, not something an
  application team scripts themselves.

---

## D-008 — Internal Communication Model
**Status:** Accepted

**Decision:** Hybrid internal communication: the Action API (D-002) is
synchronous request/response for issuing commands; state changes and
reconciliation results are published as events for anything that needs
to react (observability, plugins, notifications, the reconciliation loop
itself).

**Rationale:** This mirrors how Kubernetes itself works (API server +
watch/informers) — commands go in synchronously, state changes flow out
asynchronously. Keeps the Action API simple while giving the platform an
event backbone for drift detection (D-001) and future extensibility.

**Implications:**
- Requires an event bus/broker as a core platform component from early
  on, not bolted on later.
- Reconciliation loops (drift detection, desired-state enforcement) are
  event-driven consumers, not polling loops.
- Every Platform Action (D-002) that completes emits a corresponding
  named domain event in past tense — `ApplicationCreated`,
  `DeploymentStarted`, `DeploymentSucceeded`, `SecretRotated`,
  `IncidentOpened`, `OrganizationCreated`, and so on. AI, Notifications,
  the Incident Engine, and Audit are all just subscribers to this stream
  — no special-cased wiring per feature.

---

## D-009 — Desired State Model
**Status:** Accepted

**Decision:** NEXUS maintains its own desired-state Application Model as
the source of truth. Kubernetes manifests are a *generated, derived*
representation of that model — not the primary source of truth
themselves.

**Rationale:** This falls directly out of D-005 (Application-First): if
the Application is the primary unit of management and Kubernetes is an
implementation layer, then NEXUS's own model must be authoritative, with
K8s manifests reconciled from it. Treating K8s manifests as the source of
truth would silently contradict D-005.

**Implications:**
- Resource Manager's core job is reconciling NEXUS's desired-state model
  into the underlying Kubernetes (or other) infrastructure.
- Drift detection (D-001) compares live infrastructure state against
  NEXUS's model, not the other way around.
- This is the architectural core of the Deployment Engine — deserves its
  own detailed spec document later, not just a paragraph here.
- This authority applies fully to **Platform-Managed** resources. Other
  management modes (see D-011) have reduced reconciliation guarantees by
  design, not by oversight.
- Future-facing: alternative infrastructure providers (VM-based, Nomad,
  serverless, edge runtimes) reconcile against this same Application
  Model — Kubernetes is the first implementation this model targets, not
  the only one it assumes.

---

## D-010 — Marketplace Scope
**Status:** Accepted

**Decision:** A Marketplace Item can be any of: an Infrastructure
Service, a Business Module, a Complete Application, or a Plugin — each a
distinct typed kind with its own install semantics, but sharing the
common Resource envelope (D-006) and Action API (D-002).

**Rationale:** Inclusive by type rather than picking one category avoids
an awkward "why can't I publish X" gap later; typed kinds keep
install/upgrade logic from turning into special-cased spaghetti.

**Implications:**
- Marketplace architecture needs a kind-based extension mechanism from
  the start, not a single flat item schema.
- A Marketplace Item is a Resource (D-006) in its own right, but
  installing one produces *other*, independently-managed Resources —
  installing a PostgreSQL Marketplace Item produces an Application, a
  Deployment, a PVC, and a Secret, each with its own lifecycle. The
  Marketplace Item is not the same object as what it deploys.

---

## D-011 — Deployment Sources & Management Mode
**Status:** Accepted

**Decision:** NEXUS accepts Git repository, Docker/OCI image, Helm
chart, and raw Kubernetes YAML as deployment sources in v1. Deployment
source does *not* by itself determine how much of the platform manages
the result — that's a separate `managementMode` on the Resource envelope
(D-006):

- **Platform-Managed** — created via Git, OCI image, or Helm through the
  NEXUS Application Model. Full lifecycle: AI reasoning, Configuration
  Packs, automated rollbacks/upgrades, desired-state reconciliation
  (D-009).
- **Expert-Managed** — created via raw Kubernetes YAML or other advanced
  paths. NEXUS deploys and observes the workload but doesn't guarantee
  reconciliation or full lifecycle automation.
- **Imported / Observed-Only** — resources that existed before NEXUS, or
  otherwise fall outside its Application Model. Visibility without
  management guarantees.

Drift (D-001) is tracked as a separate `driftStatus`, orthogonal to
management mode — any managed resource, Platform- or Expert-managed, can
independently be flagged drifted.

**Rationale:** Refusing raw YAML would contradict Progressive Disclosure
— Expert users can already use kubectl, install Operators, and create
CRDs. The real distinction they need isn't "can I deploy this," it's
"how much does the platform do for me afterward," and that should be
visible in the UI, not silently assumed.

**Implications:**
- Resource envelope (D-006) needs a `managementMode` field, distinct
  from `driftStatus`.
- UI must clearly label management mode on every Application (e.g.
  "Expert Managed — advanced platform features may be unavailable").
- Deployment Engine needs a Helm-chart ingestion path alongside Git/OCI
  in v1.

---

## D-012 — Policy-Based AI Autonomy
**Status:** Accepted

**Decision:** AI operational authority is not a fixed global setting
(read-only vs. autonomous). It's resolved per Platform Action (D-002),
based on the action's risk tier, the target environment, the
organization's policy, and the caller's RBAC — the same authorization
path Dashboard, CLI, and API calls already go through.

Every Platform Action gets a declared risk tier (Low / Medium /
High-Critical) and an AI-execution policy (Auto-allowed /
Approval-required / Restricted) that can be overridden per environment —
e.g. auto-scale allowed in Development, approval-required in Production.

**Rationale:** This avoids building a parallel "AI permissions" system.
AI simply asks the existing policy engine "am I allowed to execute this
Action under current policy?" — the same question Dashboard and CLI
already implicitly answer via RBAC. Direct extension of D-002, not a new
subsystem.

**Implications:**
- Every Platform Action definition needs a declared risk tier as
  first-class metadata, not just a name and handler.
- Policy engine resolves (action × environment × organization × caller)
  → decision.
- Every AI-executed action is audited identically to a human-executed
  one — already falls out of D-002.
- Out-of-the-box default policy: Low risk → auto-allowed if permitted;
  Medium → approval required; High/Critical → always approval + strict
  RBAC. Organizations may override per environment.

---

## D-013 — Capability Provider Extensibility (v1 scope)
**Status:** Accepted

**Decision:** v1 extensibility covers backend and AI-facing surfaces
only: Resource Providers, Deployment Providers, Marketplace Items,
Notification Providers, Background Workers, AI Tool Registry entries,
Action API contributions, and Event subscribers. UI extensibility
(dashboard widgets, custom resource pages, menu items) is explicitly
deferred — the core UI stays platform-owned in v1 for consistency,
security, and maintainability.

These extensions are called **Capability Providers**, not "plugins." A
single Capability Provider may register **one or more Capabilities**
into a shared Capability Registry — e.g. a Cloudflare Provider might
register DNS, Certificate, CDN, and WAF as four distinct capabilities,
not one. This gives the Dashboard, AI Tool Registry, and Marketplace a
single consistent place to discover what's available, at the right
granularity.

**Rationale:** Real UI plugin systems (VS Code, Grafana, Backstage) are
large, dedicated engineering efforts in their own right — sandboxing
untrusted frontend code, dependency isolation, permission-aware
rendering. None of the actual v1 ecosystem targets (cloud/hypervisor
providers, DNS, notifications, backup, security scanning) require it.
Deferring it avoids solving the hardest extensibility problem before the
core platform has proven itself.

**Implications:**
- "Plugin" is retired from the vocabulary in favor of "Capability
  Provider" — update Glossary and D-006's Resource-kind list
  accordingly.
- Roadmap: v1 ships backend + AI-tool Capability Providers only; v2
  considers controlled UI extension points (not arbitrary frontend
  code); v3 (if ever) considers a full UI SDK.

---

## D-014 — SaaS-Ready Domain Model
**Status:** Accepted

**Decision:** v1 is architected to support SaaS deployment but does not
implement the full commercial SaaS feature set.

**v1 includes:** Organizations, multi-tenancy, RBAC, authentication, API
keys, basic quotas, Plans/Tiers as domain objects (not yet tied to
billing), audit logs.

**Deferred:** billing, payments, metering, subscription management,
marketplace purchases, compliance certifications (SOC 2, ISO 27001,
etc.), self-service onboarding beyond basic organization creation.

**Rationale:** Keeps the data model future-proof for SaaS without
pulling in commercial machinery before there's a reason to build it.

**Implications:**
- Plan/Tier is a first-class Resource (D-006) from v1, even though
  nothing bills against it yet.
- Auth and quota enforcement must be real in v1; billing enforcement can
  be stubbed.

---

## D-015 — Placement Policy Model
**Status:** Accepted

**Decision:** NEXUS does not hardcode which tenants get dedicated
clusters vs. shared namespaces (D-004). The Resource Manager supports
pluggable placement policies, evaluated against Organization/Plan
attributes (plan tier, GPU requirement, compliance flag, region, etc.).
*Which* specific business rules apply (e.g. "Enterprise plan → dedicated
cluster") is a business/product configuration, not an architecture
decision, and stays open until Plans are designed.

**Rationale:** Mirrors D-012's approach to AI autonomy — decide the
mechanism (policy resolution), not the specific business rule, so the
architecture doesn't need revisiting every time pricing or eligibility
changes.

**Implications:**
- Placement policy is a pluggable component, consistent with D-013's
  Capability Provider pattern — not an if/else in the Deployment Engine.
- The specific eligibility rules remain an open product decision; this
  does not block architecture.

---

## D-016 — Tenancy Hierarchy & Membership Model
**Status:** Accepted

**Decision:** `Organization → Team → Project → Environment →
Application`. A Team belongs to exactly one Organization. A Project
belongs to exactly one Organization. A user may belong to multiple
Organizations. Cross-organization collaboration happens by inviting a
user into an Organization/Team — never by sharing a Project across
Organizations.

**Rationale:** Matches how GitHub, GitLab, Azure, and Kubernetes RBAC
all model tenancy. Cross-organization resource sharing multiplies
complexity across RBAC, secrets, billing, audit, and ownership for very
little practical benefit.

**Implications:**
- Resolves what were previously two separate open questions (team
  hierarchy and project scope), since they're the same underlying
  question at two levels of the hierarchy.
- Permission resolution never has to cross an Organization boundary,
  which simplifies RBAC considerably.
- D-003's `Workspace` future-review trigger still stands as the answer
  if cross-team collaboration needs eventually outgrow this model.

---

## D-017 — Identity Provider Strategy
**Status:** Accepted

**Decision:** Identity is modeled as a pluggable Provider (consistent
with D-004's Deployment Providers and D-013's Capability Providers),
defaulting to a self-hosted WSO2 Identity Server instance for
Organizations that don't bring their own. Organizations may instead
federate an external IdP via OIDC/SAML.

**Rationale:** Small teams get working auth with zero setup; enterprises
federate their existing Azure AD, Okta, Keycloak, Google, or GitHub IdP
— the same pattern Azure DevOps uses. Modeling identity as a Provider,
not a hardcoded dependency, keeps the architecture consistent instead of
making identity a special case, and keeps the door open if WSO2 IS is
ever swapped out.

**Implications:**
- Identity Provider is a Capability Provider kind (D-013), with WSO2 IS
  as the default/reference implementation.
- RBAC and Resource ownership (D-006) reference identity via a stable
  internal user/org ID, never coupling directly to WSO2-specific
  identifiers.

---

## D-018 — Unified Resource Graph
**Status:** Accepted

**Decision:** All platform Resources (D-006) participate in a unified
Resource Graph exposing discoverable relationships between them — e.g.
`Application → Deployment → Pods → Database → Secrets → Ingress →
Domain → Certificate → Incidents`.

**Rationale:** Azure has ARM, Kubernetes has the API Server's object
graph, Backstage has its Catalog. A platform managing this many
interconnected resource kinds needs a first-class way to answer "what
does this depend on" and "what does this affect" — otherwise search, AI
context-building, and impact analysis each end up reimplementing it ad
hoc.

**Implications:**
- Search, AI context-building, impact analysis, dependency
  visualization, and a future Resource Explorer UI all consume the same
  graph rather than separate bespoke queries.
- Graph storage/engine choice (graph database vs. relational tables with
  edge modeling) is an implementation detail for the System Architecture
  document, not decided here.

---

## D-019 — Platform Action Model
**Status:** Accepted

**Decision:** Every state-changing operation in NEXUS is formally
defined as a named Platform Action — a concept referenced informally
since D-002 but never itself specified. A Platform Action is:
API-addressable, auditable, RBAC-protected, invokable identically from
AI, CLI, and Dashboard, and event-producing (D-008). No state change
enters the platform by any other path.

**Rationale:** D-002, D-008, and D-012 all reference "Platform Actions"
as if the concept were fully specified — it wasn't. This closes that gap
explicitly.

**Implications:**
- Every new feature is implemented by defining a new Platform Action
  first; UI, AI, and CLI surfaces are built against it, never the
  reverse.
- This is the actual pillar the Action API, RBAC engine, audit log, and
  event bus (D-008) all sit on top of.

---

## D-020 — Configuration & Secrets Service (Core Platform Module)
**Status:** Accepted

**Decision:** Configuration ownership (D-007) is elevated from an
implied backend concern to an explicit core platform module: the
**Configuration & Secrets Service**. It owns Configuration Packs,
Secrets, Certificates, and Configuration Profiles, and exposes all of
them to Applications purely by reference (per D-007). The storage
backend (Kubernetes Secrets, HashiCorp Vault, future providers) is a
swappable Provider, consistent with D-004/D-013's provider pattern —
Kubernetes Secrets specifically becomes an implementation detail, never
something a user is expected to think in terms of directly.

**Rationale:** What began as "how do we store secrets" evolved into a
genuinely differentiating platform capability — bundling a database URL,
TLS, monitoring hooks, backup configuration, and secret references into
one reusable named Configuration Pack (e.g. "Production PostgreSQL") is
closer to Azure's combined App Configuration + Key Vault than to a bare
secrets store. It's central enough to the platform experience to deserve
module status alongside Identity, Resource Manager, and Marketplace —
not a subsection under "Secrets."

**Implications:**
- Configuration & Secrets Service is its own entry in the Platform
  Layers view (AKB, Section 9), not folded into the Deployment Engine.
- Two new Resource kinds join the Glossary: **Certificate** and
  **Configuration Profile**.
- The secrets backend is a pluggable Provider; swapping it must never
  require Applications or Configuration Packs to change.
- A guided deployment/configuration wizard and an AI repository scanner
  that detects required dependencies are both compatible with this
  architecture and worth building — but they're Deployment Engine and AI
  Platform design work respectively, not Decision Log content. Not
  decided here, deliberately.

---

## D-021 — Long-Running Operations
**Status:** Accepted

**Decision:** A Platform Action (D-019) that cannot complete
synchronously returns an **Operation** — a trackable, addressable record
with its own lifecycle (`Pending → Running → Succeeded | Failed |
Cancelled | TimedOut`), progress reporting, and a stable `operationId`.
Callers (Dashboard, CLI, AI) poll or subscribe to the Operation's status
rather than blocking on the original command indefinitely.

**Rationale:** Actions like `DeployApplication`, `CreateDatabase`,
backups, Marketplace installs, and multi-step AI execution cannot
honestly resolve in a single synchronous response. Without a formal
Operation concept, every long-running Action would invent its own ad
hoc progress-tracking — a direct violation of Composition over Special
Cases.

**A deliberate divergence from Azure/Kubernetes convention, stated
explicitly:** both treat "operations" as a category separate from
"resources." NEXUS doesn't — an Operation is modeled as its own Resource
kind (D-006), with the standard `metadata`/`spec`/`status` envelope,
because that gets it uniform RBAC, audit, and eventing for free, the
same as everything else. Inventing a second, parallel object model for
"things that aren't quite Resources" would itself be the special case
this platform's principles argue against.

**Implications:**
- `Operation` joins the Glossary as a new Resource kind.
- The "commands are synchronous" rule (Platform Blueprint, System
  Architecture) is refined, not broken: the command always synchronously
  returns *something* — either a completed result, or an Operation
  handle to track. The caller is never left blocking indefinitely.
- An Operation references the `actionId` it tracks and the target
  Resource(s) the Action operates on.
- Cancellation and rollback are themselves Platform Actions, invoked
  against a running Operation — not bespoke mechanisms per Action type.

---

## D-022 — Infrastructure Provisioning (resolves OQ-016)
**Status:** Accepted

**Decision:** NEXUS provisions underlying compute infrastructure —
Kubernetes clusters and standalone VMs — itself, via a new
**Infrastructure Provisioning Provider** category (D-013's pattern),
sitting one layer *below* the existing Deployment Provider Contract.
`Cluster` and `Virtual Machine` join the Glossary as new Resource kinds.
"Bring your own cluster" is no longer the only supported mode — when a
configured Infrastructure Provisioning Provider supports the target
(a cloud API, Proxmox, or bare-metal bootstrap automation), NEXUS can
create the substrate itself.

**Rationale:** This is the gap named honestly in `OPEN_QUESTIONS.md`'s
OQ-016 — Deployment Provider Contract only ever assumed a cluster
already existed. Without this, NEXUS cannot honestly claim
Azure-ARM-style parity (provisioning AKS, a VM, or a Resource Group's
worth of compute) — it could only ever be "deploy onto infrastructure
you already have," a materially narrower product.

**The layering, stated precisely so this doesn't get conflated with
what already exists:**
```
Infrastructure Provisioning Provider   ← new (this decision)
  ProvisionCluster() / ProvisionVirtualMachine()
        ↓ produces
   Cluster / VirtualMachine (new Resource kinds)
        ↓ becomes the target for
Deployment Provider (D-004, unchanged)
  Deploy() / Scale() / Observe()
```

**Implications:**
- `Cluster` and `Virtual Machine` are new Resource kinds (Glossary,
  Core Resource Model Section 3).
- A new bounded context/service, **Infrastructure Provisioning**, owns
  them — a Supporting subdomain (DDD Section 2's classification
  reasoning: necessary and NEXUS-shaped, but provisioning compute isn't
  itself the differentiator; what NEXUS does with it is).
- **`DEPLOYMENT_PROVIDER_CONTRACT.md` is explicitly NOT reopened by
  this decision.** It remains frozen exactly as it was — a `Cluster`
  this new layer provisions simply becomes the `target` a Deployment
  Provider already knows how to operate against. The two layers compose;
  they do not merge. This is deliberate: the earlier freeze condition
  ("only reopen if a second Provider reveals a flaw, or Deployment
  Engine cannot express something") was never triggered — this is a new
  layer beneath it, not a flaw in it.
- Placement Policy (D-015) gains a new consideration — whether to
  provision new compute or reuse existing — but this is a Placement
  Policy decision, not something the Provisioning Provider itself
  decides.
- Provisioning credentials (cloud API keys, Proxmox credentials) are
  managed through Configuration & Secrets Service like any other
  credential (D-007, D-020) — the provisioning layer never hardcodes or
  specially handles them.

---

## D-023 — Deployment Profile & Default Footprint (resolves OQ-015)
**Status:** Accepted

**Decision:** NEXUS does not define a "Lean" homelab profile. A real
event broker, a real Identity Provider (WSO2 IS, D-017 unchanged), and a
real Graph Query Store capability are a fixed cost at any deployment
size — not a topology that gets swapped out for a lighter-weight variant
on smaller hardware.

**Rationale:** One code path to build, test, and reconcile is consistent
with `ARCHITECTURAL_PRINCIPLES.md`'s Composition over Special Cases
stance. A scaled-down variant would mean forking the capability
contracts in `SYSTEM_ARCHITECTURE.md` Section 7 into a "full" and a
"lean" version of each — exactly the kind of special-casing that
principle rules out. Nothing about running the full stack precludes
running it on modest hardware; the objection is to a second,
reduced-capability architecture path, not to small deployments.

**Implications:**
- D-017 (Identity Provider Strategy) is unchanged — WSO2 IS remains the
  default, with federation via OIDC/SAML for organizations that bring
  their own.
- `SYSTEM_ARCHITECTURE.md` Sections 7.1 (Durable Event Bus) and 7.3
  (Graph Query Store) need no edit — they already state *required
  properties*, not a topology exception, so there is nothing to walk
  back.
- No new Glossary term.
- This does not preclude running the full stack on modest/homelab
  hardware later (a deployment-size question); it precludes a
  materially reduced-capability architecture path (an architecture
  question). Those are different questions, and only the second one is
  what OQ-015 asked.

---

## D-024 — Resource Envelope Parent Scope

**Status:** Accepted

**Decision:** The base Resource envelope's `Metadata` (Core Resource Model
§2.1) gains a `parentResourceId` field, identifying a Resource's immediate
containing parent (e.g. an Environment's parent is its Project). Callers
that don't set it default to their `organizationId` — the same scoping
every existing Resource already has today, so no existing caller changes.
This is an Implication of D-006 (Common Resource Model), the same way
D-011 added `managementMode` to the envelope: an additive field, not a
supersession of D-006's shape, which was always described by category
("identity, tenant scope, ownership, labels/metadata, status, audit
trail"), never as a closed field list.

**Rationale:** Core Resource Model §8 requires Resource name uniqueness
"within its immediate parent scope" — e.g. two Environments named `dev` in
two different Projects of the same Organization are legitimate, but
Step 1's schema only enforces the coarser `(organizationId, kind, name)`
uniqueness, which rejects the second one. This is an active correctness
gap, not speculative hardening, and Resource Manager (Step 5) owns closing
it per `RESOURCE_MANAGER.md` §2's "enforce base-envelope validation...
name uniqueness within parent scope."

A generic envelope field was chosen over the alternative (a purely
app-layer check against per-kind, spec-embedded parent references,
leaving the envelope and schema untouched) because it also serves two
other known near-term needs without a further schema change:
`policy.Engine`'s RBAC scope-walk (Team/Project/Environment-scoped
`RoleAssignment`s are already storable but nothing walks them yet, pending
real parent-chain data) and the Resource Graph (Step 6, D-018), which
needs parent/child edges as one of its relationship types. An app-layer-only
check would also leave a real race window: a concurrent create between the
check and the insert could still slip past the coarser DB constraint,
so the underlying bug wouldn't actually be fixed, only narrowed.

**Scope, explicitly bounded against D-018 (Unified Resource Graph):**
`parentResourceId` is a single "immediate containment parent" reference for
envelope-level concerns (name uniqueness, RBAC scope-walk) — analogous to
Kubernetes' `ownerReferences` — not a competing relationship model.
`RESOURCE_MANAGER.md` already excludes "Resource Graph traversal/edges
(D-018)" from Resource Manager's ownership; this decision doesn't change
that boundary. Resource Graph (Step 6) will consume `parentResourceId` as
one input among the many typed edges it builds (`Application → Deployment
→ Pods → Database → Secrets → Ingress → Domain → Certificate → Incidents`,
D-018's own example) — it is not replaced by this field.

**Supersedes:** an informal guess in `IMPLEMENTATION_NOTES.md` (2026-07-06,
Step 1), which predicted this gap would be resolved "not by adding a
generic `parentId` field to the base envelope." That was an implementation
note, not a prior Decision Log entry, so nothing here is a formal
supersession in the D-0NN sense — but the note is moved to
`IMPLEMENTATION_NOTES.md`'s Resolved section, pointing at this entry,
rather than left to silently contradict it.

**Implications:**
- `resource.Metadata` gains `ParentResourceID uuid.UUID`; `Core Resource
  Model` §2.1's envelope table should note this field alongside
  `organizationId`.
- `resource.CreateInput` gains an optional `ParentResourceID` — unset
  defaults to `OrganizationID`, so every existing caller (`operation.
  Tracker`, `vslice`'s remaining handlers, `cpactions`) needs zero code
  changes and keeps today's effective `(organizationId, kind, name)`
  scoping.
- The Postgres unique index moves from `(organization_id, kind, name)` to
  `(organization_id, kind, name, parent_resource_id)` — an
  implementation-tier migration, not decided here.
- Resource Manager (Step 5) is the first real setter, for Environment →
  its Project.
- No new Glossary term — this is a new field on the already-defined
  "Resource" term, not a new concept in the ubiquitous language.
- `ARCHITECTURE_KNOWLEDGE_BASE.md` §3's domain-hierarchy diagram already
  depicts this exact parent-child nesting (Organization → Team/Project →
  Environment → Application) — this formalizes an already-established
  mental model into a real field; the AKB needs no correction.
- Went through `architecture-review-checklist` before this entry (full
  pass, all items — no Principle or Decision conflicts, D-006/D-011
  precedent confirmed, D-018 boundary confirmed non-overlapping).

---