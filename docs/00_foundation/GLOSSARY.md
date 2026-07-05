# NEXUS — Glossary

> This is not a reference list — it's the ubiquitous language of NEXUS
> (Domain-Driven Design sense). Every future document uses these terms
> exactly as defined here. If a document needs a term to mean something
> slightly different, that's a signal to come back and fix the
> definition, not to quietly redefine it in place.
>
> Each entry answers: What is it? Why does it exist? Who owns it? What is
> it NOT? What does it relate to? What's its lifecycle? What's its
> canonical identifier field name (used consistently across API,
> database, events, and audit)?
>
> **Status: Complete — v1 core vocabulary.** New terms may still be
> added as later documents surface them, but this covers everything
> referenced by D-001 through D-019.

---

## Resource
**What it is:** The common envelope every first-class NEXUS object
conforms to — identity, tenant scope, ownership, labels/metadata,
status, and audit trail (D-006).

**Why it exists:** Enables uniform RBAC, auditing, eventing (D-008), and
Resource Graph participation (D-018) across a large and growing object
catalog, without bespoke handling per object type.

**Who owns it:** The Resource Manager is the system of record for every
Resource's canonical representation.

**What it's NOT:** Not a Kubernetes object. A Kubernetes Deployment/Pod
is what a Platform-Managed Application *reconciles into* (D-009) — it
isn't itself a NEXUS Resource unless explicitly imported as one
(Observed-Only mode, D-011).

**Relates to:** Every other term in this Glossary is a "kind" of
Resource. Resources are the nodes of the Resource Graph (D-018).

**Lifecycle:** Created → Active → (Drifted)? → Updated* →
Deleted/Archived. Identified by a stable, platform-generated internal ID
— never by an external or mutable name (Stable Internal Identity
principle).

**Canonical Identifier:** `resourceId` — the base field every other
Resource kind's ID field (below) specializes.

---

## Organization
**What it is:** The top-level tenant boundary in NEXUS. Every Team,
Project, Environment, and Application exists inside exactly one
Organization.

**Why it exists:** Enforces the multi-tenant boundary (D-003, D-004) —
RBAC, secrets, billing, and audit never cross this line (D-016).

**Who owns it:** Created by whoever completes signup/onboarding;
ownership is transferable via a Platform Action.

**What it's NOT:** Not a Team (a grouping *within* an Organization) and
not a Project (a body of work *within* an Organization). Not the same
concept as D-004's shared-vs-dedicated-cluster split — that's an
infrastructure placement decision (D-015) about *where* an
Organization's workloads run, not part of what an Organization *is*.

**Relates to:** Contains Teams and Projects (D-016). Has a Plan/Tier
(D-014). Has an Identity Provider configuration (D-017). Has a placement
outcome (D-015).

**Lifecycle:** Created (signup) → Active → (Suspended)? → Deleted. A
single user may belong to multiple Organizations (D-016).

**Canonical Identifier:** `organizationId`

---

## Team
**What it is:** A grouping of users within exactly one Organization
(D-016), used to assign roles and permissions collectively.

**Why it exists:** Matches how GitHub/GitLab/Azure model collaboration —
managing permissions at team granularity instead of re-granting access
per user per Project.

**Who owns it:** Managed by Organization admins or delegated Team
admins.

**What it's NOT:** Never cross-Organization (D-016). Not the same as a
Project's contributor list — a Team can be granted access to zero, one,
or many Projects.

**Relates to:** Belongs to exactly one Organization. Can be granted RBAC
roles on one or more Projects.

**Lifecycle:** Created → Active → Archived/Deleted. Membership changes
are audited Platform Actions (D-019).

**Canonical Identifier:** `teamId`

---

## Project
**What it is:** A logical grouping of Applications within exactly one
Organization (D-016) — typically a product, service boundary, or body of
work.

**Why it exists:** A scope smaller than "the whole Organization" but
larger than "one Application," for RBAC, cost visibility, and organizing
related Applications (e.g. a set of microservices for one product).

**Who owns it:** Belongs to an Organization; access controlled through
Team RBAC grants.

**What it's NOT:** Not an Environment — one Project contains multiple
Environments of the same Applications. Not a Workspace (D-003's
future-review concept — deliberately not built yet).

**Relates to:** Belongs to one Organization. Contains Environments,
which contain Applications.

**Lifecycle:** Created → Active → Archived/Deleted.

**Canonical Identifier:** `projectId`

---

## Environment
**What it is:** A named deployment context within a Project (e.g.
`development`, `staging`, `production`) that Applications are deployed
into.

**Why it exists:** The same Application needs different configuration,
scaling, and policy depending on where it runs — AI autonomy policy
(D-012) and placement policy (D-015) are both explicitly scoped per
Environment.

**Who owns it:** Belongs to a Project.

**What it's NOT:** Not necessarily a separate cluster or namespace —
*how* an Environment maps to underlying infrastructure is a Deployment
Provider (D-004) concern, not part of what an Environment fundamentally
is.

**Relates to:** Belongs to one Project. Contains Application instances
— a given Application is deployed once per Environment it's active in.

**Lifecycle:** Created → Active → Archived/Deleted.

**Canonical Identifier:** `environmentId`

---

## Application
**What it is:** The primary unit of management in NEXUS (D-005) — a
deployable workload defined by a desired-state Application Model (D-009)
that the Resource Manager reconciles into infrastructure.

**Why it exists:** Users think in applications, not Deployments,
ReplicaSets, or ConfigMaps (D-005). This is the object AI, Dashboard,
CLI, and API all operate on primarily (D-002).

**Who owns it:** Belongs to exactly one Project; instantiated into one
or more Environments.

**What it's NOT:** Not the same as a Kubernetes Deployment — the K8s
Deployment is one of the infrastructure resources an Application
reconciles into (D-009), not the Application itself. Not a Marketplace
Item, though installing one may *produce* an Application (D-010).

**Relates to:** Belongs to a Project; instantiated per Environment. Has
a `managementMode` (Platform-Managed / Expert-Managed / Observed-Only,
D-011) and a `driftStatus` (D-001) as Resource-level fields. Participates
in the Resource Graph (D-018) alongside its Deployments, Pods, Database,
Secrets, and Ingress.

**Lifecycle:** Created (from a Git/OCI/Helm/YAML source, D-011) →
Deployed → (Scaled | Updated | Rolled back)* → (Drifted)? →
Deleted/Archived.

**Canonical Identifier:** `applicationId`

---

## Platform Action
**What it is:** A named, API-addressable, RBAC-protected, auditable,
event-producing unit representing every state-changing operation in
NEXUS (D-019).

**Why it exists:** Guarantees no state change bypasses RBAC, audit, or
eventing, and makes Dashboard, AI, and CLI true equals rather than one
wrapping another (D-002).

**Who owns it:** Defined by the service implementing it; invoked through
the internal Action API.

**What it's NOT:** Not a raw REST endpoint — a single Platform Action
may be exposed over REST, invoked by AI, and triggered by CLI, all
mapping to the same underlying definition. Not a raw Kubernetes API
call — those exist only inside Expert-Managed workflows (D-011), and
even *granting* that escape-hatch access happens through a Platform
Action.

**Relates to:** Every Resource mutation happens through one. Has a risk
tier and an AI-execution policy (D-012). Produces domain events (D-008).

**Lifecycle:** Defined at build time (part of a service's contract) →
invoked at runtime → Pending/Executing → Succeeded/Failed → permanently
audited.

**Canonical Identifier:** `actionType` (the definition, e.g.
`DeployApplication`) and `actionId` (a specific invocation of it).

---

## Capability Provider
**What it is:** A pluggable extension that registers one or more
Capabilities (DNS, Storage, Notifications, AI Tool, etc.) into the
Capability Registry (D-013).

**Why it exists:** Lets the ecosystem extend backend and AI-facing
surfaces without touching core platform code — and one Provider
registering *several* capabilities avoids the "one plugin = one
capability" trap (D-013's wording refinement).

**Who owns it:** Authored by the NEXUS core team or third parties;
installed per-Organization via the Marketplace (D-010) or platform
configuration.

**What it's NOT:** Not a UI plugin — that's explicitly deferred (D-013).
Not the same category as Deployment Provider or Identity Provider,
though both of those are *implemented as* Capability Provider kinds
(D-017).

**Relates to:** Registers Capabilities consumed by the Deployment
Engine, Notification system, AI Tool Registry, and Marketplace.

**Lifecycle:** Installed → Enabled/Disabled per Organization → Upgraded
→ Uninstalled.

**Canonical Identifier:** `capabilityProviderId` (the provider) and
`capabilityId` (each capability it registers).

---

## Deployment Provider
**What it is:** A pluggable implementation of *how and where* an
Application's desired state gets realized — e.g. shared-cluster vs.
dedicated-cluster Kubernetes today, and non-K8s targets eventually
(D-004, D-009).

**Why it exists:** Keeps isolation strategy (D-004) and infrastructure
target from being hardcoded platform workflows — shared and dedicated
clusters are two implementations of one interface, not two code paths.

**Who owns it:** Implemented by the Resource Manager/Deployment Engine;
selected via Placement Policy (D-015).

**What it's NOT:** Architecturally the same pattern as a Capability
Provider (pluggable provider), but scoped specifically to deployment
targets, not general capabilities.

**Relates to:** Chosen per Application/Environment via Placement Policy.
Reconciles the Application Model (D-009) into real infrastructure.

**Lifecycle:** Registered → available for placement → selected per
Environment → can in principle be swapped without changing the
Application Model itself.

**Canonical Identifier:** `deploymentProviderId`

---

## Identity Provider
**What it is:** A pluggable authentication backend for an Organization —
WSO2 Identity Server by default, or a federated external IdP via
OIDC/SAML (D-017).

**Why it exists:** Zero-setup auth for small teams, familiar federation
for enterprises — without making identity a hardcoded special case.

**Who owns it:** Configured per Organization; the default WSO2 IS
instance is operated by the platform itself.

**What it's NOT:** Not the same as RBAC (below) — the Identity Provider
authenticates *who* someone is; RBAC governs *what* they're allowed to
do inside NEXUS once authenticated.

**Relates to:** Every user's stable internal ID (Stable Internal
Identity principle) is what RBAC and Resource ownership actually
reference, regardless of which Identity Provider authenticated them.

**Lifecycle:** Configured at Organization setup → users authenticate
against it continuously → can be re-federated or swapped without
breaking internal ownership records.

**Canonical Identifier:** `identityProviderId` (the configuration);
`userId` (the stable internal identity it resolves to).

---

## Placement Policy
**What it is:** The pluggable decision logic that resolves which
Deployment Provider (and therefore which isolation strategy) an
Organization's workloads use (D-015).

**Why it exists:** Separates the *mechanism* of deciding placement from
the *business rule* of which plans/attributes qualify for what — the
latter stays an open, configurable product decision (OQ-002), not
hardcoded architecture.

**Who owns it:** Evaluated by the Resource Manager at
Environment/Application placement time.

**What it's NOT:** Not a Plan/Tier itself — a Plan/Tier is an input a
Placement Policy can evaluate, not the policy.

**Relates to:** Consumes Organization/Plan attributes as input; outputs
a chosen Deployment Provider.

**Lifecycle:** Evaluated at placement time (Application/Environment
creation), and can be re-evaluated on plan change.

**Canonical Identifier:** `placementPolicyId`

---

## Resource Graph
**What it is:** The unified graph of relationships between all Resources
— e.g. `Application → Deployment → Pods → Database → Secrets → Ingress →
Domain → Certificate → Incidents` (D-018).

**Why it exists:** A single source for search, AI context-building,
impact analysis, dependency visualization, and a future Resource
Explorer — instead of every consumer reimplementing relationship
tracking independently.

**Who owns it:** Maintained by the Resource Manager as Resources are
created, updated, and deleted; queried by many consumers (AI, Dashboard,
Incident Engine).

**What it's NOT:** Not the same thing as a single "Resource" — the Graph
is the aggregate structure connecting Resources, not a Resource kind
itself. Its storage engine (graph database vs. relational edge tables)
is a System Architecture decision, not defined here.

**Relates to:** Every Resource is a node. Platform Actions and their
events (D-008) are what update graph edges over time.

**Lifecycle:** Continuously updated as Resources are created, related,
and deleted — not a batch or periodic process.

**Canonical Identifier:** N/A — an aggregate structure, not an
addressable instance. Individual edges may carry an `edgeId` for audit
purposes; nodes are just `resourceId` references.

---

## RBAC / Role
**What it is:** The authorization model governing what an authenticated
identity is permitted to do — expressed as Roles assigned to Users or
Teams, scoped to an Organization, Project, or Environment.

**Why it exists:** Separates authentication (*who* you are — Identity
Provider) from authorization (*what* you can do), so that every Platform
Action can be checked identically regardless of caller — Dashboard, AI,
or CLI (D-002, D-012).

**Who owns it:** Enforced by the Policy Engine at Platform Action
invocation time (D-019); Roles are managed by Organization/Team admins.

**What it's NOT:** Not the Identity Provider (that authenticates
identity). Not a Placement Policy (that governs infrastructure
placement, not permissions) — both are separate policy mechanisms that
happen to share the same underlying "policy resolution" pattern.

**Relates to:** Every Platform Action invocation resolves `(caller
identity × Role × Resource scope) → allow/deny` — the exact mechanism
D-012 extends to cover AI callers.

**Lifecycle:** Role defined → assigned to a User/Team at a scope →
evaluated on every Action invocation → revoked/reassigned as needed.

**Canonical Identifier:** `roleId` (the role definition),
`roleAssignmentId` (a specific grant of a role to a user/team at a
scope).

---

## Plan / Tier
**What it is:** A named commercial/service tier attached to an
Organization (D-014), describing entitlements — quotas, feature access,
placement eligibility — rather than billing itself.

**Why it exists:** Needed as a real domain object from v1 so Placement
Policy (D-015) and quota enforcement (D-014) have something concrete to
evaluate, even before billing/subscription management exists.

**Who owns it:** Defined by the platform (or later, by pricing/product);
assigned to an Organization.

**What it's NOT:** Not a billing subscription — that's explicitly
deferred (D-014). Not a Placement Policy itself — a Plan is an *input* a
Placement Policy evaluates.

**Relates to:** Attached to an Organization. Read by Placement Policy
and quota enforcement.

**Lifecycle:** Defined → assigned to an Organization at signup or
upgrade → changed over time → never silently affects existing Resources
without an explicit reconciliation/migration step.

**Canonical Identifier:** `planId` (the definition),
`organizationPlanId` (the specific assignment to an Organization, if
tracked with its own history).

---

## Configuration Pack
**What it is:** A reusable, named bundle of configuration (env vars,
feature flags, references to Secrets) that Applications consume by
reference — platform-owned per D-007.

**Why it exists:** Centralizes configuration ownership so rotation,
auditing, and environment promotion are enforceable platform-wide
(D-007) instead of ad hoc per application.

**Who owns it:** Managed by the Configuration Service; referenced, not
copied, by Applications.

**What it's NOT:** Not a Secret itself — a Configuration Pack can
reference Secrets, but Secrets are their own Resource kind with their
own rotation lifecycle (`RotateSecret`, D-002).

**Relates to:** Attached to an Application per Environment. Changes are
Platform Actions and emit events (D-008) so the Deployment Engine can
react.

**Lifecycle:** Created → attached to Application(s) → versioned on
change → promoted across Environments → retired.

**Canonical Identifier:** `configPackId`

---

## Marketplace Item
**What it is:** An installable, typed Resource — Infrastructure Service,
Business Module, Complete Application, or Capability Provider —
published to the Marketplace (D-010).

**Why it exists:** Inclusive-by-type packaging lets the ecosystem
publish anything useful without forcing everything into one shape, while
keeping installation semantics distinct per kind.

**Who owns it:** Published by the NEXUS core team or third parties;
installed per-Organization/Project.

**What it's NOT:** Not the same object as what it deploys — installing a
Marketplace Item produces independently-managed Resources (an
Application, Deployment, PVC, Secret, etc.), per D-010's clarification.

**Relates to:** Installing one is a Platform Action. Produced Resources
participate in the Resource Graph (D-018) like any other.

**Lifecycle:** Published → Installed → Upgraded → Uninstalled
(uninstalling doesn't necessarily delete produced Resources — that's an
explicit choice made at uninstall time).

**Canonical Identifier:** `marketplaceItemId` (the catalog listing),
`installationId` (a specific install into an Organization/Project).

---

## Incident
**What it is:** A correlated operational event representing something
requiring human or AI attention — a failed deployment, a detected drift,
a resource-exhaustion alert.

**Why it exists:** Gives Observability (Observable by Default principle)
and the Incident Engine a first-class object to track, rather than raw
logs/alerts with no lifecycle.

**Who owns it:** Created by the Incident Engine, typically triggered by
domain events (D-008); assigned to a user/Team for resolution.

**What it's NOT:** Not the same as a raw event (D-008) — an Incident is
usually correlated from one or more events, with its own lifecycle and
resolution state.

**Relates to:** References the Resource(s) involved via the Resource
Graph (D-018) — which Application, which Environment. Can trigger AI
recommend/execute actions per D-012's policy.

**Lifecycle:** Opened (`IncidentOpened`, D-008) → Acknowledged →
Investigating → Resolved/Closed → (Postmortem, optionally).

**Canonical Identifier:** `incidentId`

---

## AI Agent
**What it is:** An identity representing the AI acting on Platform
Actions (D-002, D-012) — distinct from a human User, but subject to the
same RBAC/policy evaluation.

**Why it exists:** Lets the policy engine distinguish "this Action was
invoked by AI" for policy purposes (D-012), and ensures every
AI-initiated change is attributable and auditable exactly like a
human's.

**Who owns it:** One (or more, per scope/purpose) per Organization;
configured with its own policy defaults.

**What it's NOT:** Not a Capability Provider's "AI Tool" registration
(D-013) — that's a capability the AI Agent can *use*, not the Agent's
identity itself.

**Relates to:** Invokes Platform Actions (D-002) subject to
Policy-Based AI Autonomy (D-012). Consults the Ground Truth Hierarchy
principle for facts.

**Lifecycle:** Provisioned per Organization → operates continuously →
policy/permissions adjustable without re-provisioning.

**Canonical Identifier:** `aiAgentId`

---

## Cluster
**What it is:** A provisioned Kubernetes cluster (or other
container-orchestration substrate) that a Deployment Provider operates
against once it exists (D-022).

**Why it exists:** Separates "the compute substrate exists" from "an
Application is deployed onto it" — Cluster is the former, Application
and Database are the latter.

**Who owns it:** The Infrastructure Provisioning Service; provisioned
via an Infrastructure Provisioning Provider (a cloud API, Proxmox, or
bare-metal bootstrap automation).

**What it's NOT:** Not a Deployment Provider itself — a Cluster is a
Resource *managed by* the provisioning layer; the existing Deployment
Provider Contract (D-004) then targets it, unchanged. Not an
Environment — an Environment is a logical Tenancy concept; a Cluster is
the physical/virtual substrate one or more Environments' workloads may
run on.

**Relates to:** Referenced by Placement Policy (D-015) as a candidate
placement target. Environments/Applications are scheduled onto a
Cluster via the resolved Deployment Provider.

**Lifecycle:** Requested → Provisioning → Active → (Scaled: node
count)* → (Drifted)? → Deprovisioning → Deleted.

**Canonical Identifier:** `clusterId`

---

## Virtual Machine
**What it is:** A provisioned standalone VM — not part of a Kubernetes
cluster — for workloads or infrastructure components needing direct
VM-level access (D-022).

**Why it exists:** Not every future workload target is a Kubernetes
cluster (D-004's own future-facing note already anticipated non-K8s
targets) — a VM is the simplest such target.

**Who owns it:** The Infrastructure Provisioning Service; provisioned
via the same Infrastructure Provisioning Provider category as Cluster.

**What it's NOT:** Not a Database or Application's runtime — a VM is
raw compute. What runs on it, if NEXUS manages that directly, is a
separate future concern (a VM-targeting Deployment Provider, or the
already-named future Interactive Access Provider,
`DEPLOYMENT_PROVIDER_CONTRACT.md` Section 8).

**Relates to:** Referenced by Placement Policy, same as Cluster.

**Lifecycle:** Requested → Provisioning → Active → (Resized)* →
(Drifted)? → Deprovisioning → Deleted.

**Canonical Identifier:** `virtualMachineId`

---

## Alert Rule
**What it is:** A named threshold condition on a metric or condition
(e.g. "CPU > 90% for 5 minutes") that, when triggered, signals
Incident Engine to open an Incident.

**Why it exists:** Observability's own spec named alerting as a
deferred Future Extension; this is that extension, promoted once a real
need existed (Observable by Default principle applied to proactive, not
just reactive, diagnosis).

**Who owns it:** The Observability service; evaluated against telemetry
it already aggregates.

**What it's NOT:** Not an Incident itself — an Alert Rule firing
*produces* a signal (`AlertTriggered`) that Incident Engine consumes and
correlates into an Incident (`INCIDENT_ENGINE.md`, Section 6), the same
pattern already used for `DeploymentFailed`. The rule and the resulting
ticket are different Resources with different owners.

**Relates to:** Scoped to a Resource or Resource kind. Firing produces
an `AlertTriggered` event consumed by Incident Engine — and, for
`Critical`-severity rules specifically, also consumed directly by the
Notification Service in parallel, bypassing correlation delay for
instant paging (`OBSERVABILITY.md`, Section 10; Platform Blueprint's
Notification Service entry).

**Lifecycle:** Created → Enabled/Disabled → (Firing | Not Firing, an
observed state, not a phase transition) → Deleted.

**Canonical Identifier:** `alertRuleId`

---

## Certificate
**What it is:** A TLS certificate managed by the Configuration & Secrets
Service (D-020) — a Resource kind in its own right (D-006).

**Why it exists:** Makes TLS a first-class configuration concern instead
of a manually-managed Kubernetes Secret, consistent with Application
First and Platform Owns Configuration (D-007).

**Who owns it:** The Configuration & Secrets Service; issued and renewed
via a certificate-issuing Capability Provider (e.g. an ACME/Let's
Encrypt provider), consistent with the Provider pattern.

**What it's NOT:** Not a generic Secret, though it may be stored via the
same backend Provider — Certificates have their own renewal lifecycle
that generic Secrets don't.

**Relates to:** Referenced by Configuration Packs and Applications
(typically via Ingress). Rotation/renewal is a Platform Action, audited
like `RotateSecret`.

**Lifecycle:** Requested/Issued → Active → (Renewed)* →
Expired/Revoked.

**Canonical Identifier:** `certificateId`

---

## Configuration Profile
**What it is:** A named preset binding an Environment to a set of
Configuration Packs and default values appropriate for that context —
e.g. "Development" (SQLite, mail-catcher, Redis disabled) vs.
"Production" (PostgreSQL HA, Redis cluster, real SMTP, TLS).

**Why it exists:** Lets switching an Application's entire configuration
posture between contexts be a single choice instead of editing dozens of
environment variables individually.

**Who owns it:** The Configuration & Secrets Service; applied per
Environment.

**What it's NOT:** Not the same as a Configuration Pack — a Pack is one
reusable bundle for one dependency (e.g. "Production PostgreSQL"); a
Profile is a higher-level preset that can reference several Packs at
once for a whole Environment.

**Relates to:** Applied to an Environment; references one or more
Configuration Packs.

**Lifecycle:** Defined → Applied to an Environment → (Overridden
per-Application if needed) → Reapplied/Changed.

**Canonical Identifier:** `configProfileId`

---

## Secret
**What it is:** A sensitive value (password, API key, token, private key)
managed by the Configuration & Secrets Service (D-020), referenced by
logical name rather than embedded directly in Applications or
Configuration Packs (D-007).

**Why it exists:** Central rotation, auditing, and access control require
secrets to be owned by the platform, not scattered across application
configuration.

**Who owns it:** The Configuration & Secrets Service; stored via a
pluggable backend Provider (D-004/D-013 pattern) — Kubernetes Secrets,
Vault, or future providers.

**What it's NOT:** Not a Certificate — Certificates are a distinct
Resource kind with their own renewal lifecycle (D-020), even though both
may share the same backend Provider. Not a Configuration Pack — a Pack
may *reference* one or more Secrets, but a Secret is its own Resource.

**Relates to:** Referenced by Configuration Packs and Applications by
logical name, never by raw value. Rotation (`RotateSecret`) is a
Platform Action (D-002) and emits a `SecretRotated` event (D-008).

**Lifecycle:** Created → Active → Rotated* → Revoked/Deleted.

**Canonical Identifier:** `secretId`

---

## Database
**What it is:** A provisioned data-store instance (e.g. PostgreSQL,
MySQL, Redis) an Application depends on — created via a Platform Action
(`CreateDatabase`) directly, or produced as a Resource by installing a
Marketplace Item (D-010).

**Why it exists:** Needs to be a first-class, independently-managed
Resource so it participates in the Resource Graph (D-018), has its own
lifecycle (backups, scaling, credential rotation), and can be referenced
by multiple Applications via Configuration Packs.

**Who owns it:** Provisioned through a Deployment Provider; the
underlying engine (Postgres, Redis, etc.) is itself a Capability
(D-013). Belongs to a Project/Environment, like an Application.

**What it's NOT:** Not the same as the Secret holding its credentials —
those are separate Resources, typically bundled together into a
Configuration Pack (e.g. "Production PostgreSQL").

**Relates to:** Referenced by Applications via Configuration Packs and
Profiles. A node in the Resource Graph connected to the Applications
that depend on it.

**Lifecycle:** Provisioned → Active → (Scaled | Backed up | Restored)*
→ (Drifted)? → Deleted.

**Canonical Identifier:** `databaseId`

---

## Operation
**What it is:** A trackable, addressable record of a long-running
Platform Action's progress (D-021) — distinct from the Action invocation
itself.

**Why it exists:** Actions like `DeployApplication` or a Marketplace
install can't honestly resolve synchronously. Operation gives every
long-running Action the same progress/cancellation/status model instead
of each one inventing its own.

**Who owns it:** Created by the Platform Control Plane when a Platform
Action is accepted but not immediately completed.

**What it's NOT:** Not the same as the Platform Action itself — Action
is the request/definition; Operation is the tracked execution of one
specific invocation of it. Not a substitute for the automatic lifecycle
events (Core Resource Model, Section 5.2) — an Operation's own status
changes still emit events.

**Relates to:** References the `actionId` it tracks and the target
Resource(s) the Action operates on. Cancellation/rollback are Platform
Actions invoked against a running Operation.

**Lifecycle:** `Pending → Running → (progress updates) → Succeeded |
Failed | Cancelled | TimedOut`.

**Canonical Identifier:** `operationId`

---