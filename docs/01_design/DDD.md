# NEXUS — Domain-Driven Design (DDD)

**Layer:** Design (not frozen — builds on Foundation v1.0, Core Resource
Model, Vertical Slice, and Platform Blueprint)

> Goal: reduce domain and transactional uncertainty — the same way the
> Core Resource Model reduced data-model uncertainty and the Blueprint
> reduced ownership uncertainty. This document tests the Blueprint's
> Section 1 bounded-context preview against actual DDD criteria
> (transactional consistency, aggregate ownership); it doesn't just
> formalize it as given. One real divergence turned up — flagged in
> Section 3.

---

## 1. Method

A **bounded context** needs its own ubiquitous language and, critically,
its own transactional consistency boundary — changes inside it can be
made atomically; changes crossing it cannot. A **service** (Blueprint,
Section 2) is an implementation unit; the two aren't automatically 1:1.
In particular: a service that owns no aggregate (the Blueprint already
flagged Deployment Engine and Action API this way) is a **domain
service** operating *within* a context, not a context of its own.

Each business subdomain is classified as:
- **Core** — where NEXUS's actual value/differentiation lives; worth
  custom engineering investment.
- **Supporting** — necessary, NEXUS-specific, but not differentiating.
- **Generic** — a solved problem; custom-built for now, but a candidate
  to replace with off-the-shelf tooling without changing the domain
  model around it.

---

## 2. Subdomain classification

| Subdomain | Type | Why |
|---|---|---|
| Workloads (Application, Database) | **Core** | The Application-First identity of the whole platform (D-005) lives here. |
| Configuration & Secrets | **Core** | D-020's own rationale: Configuration Packs are one of the platform's actual differentiators, not a commodity secrets store. |
| AI | **Core** | Interface Parity (D-002) makes this a first-class differentiator, not a bolt-on feature. |
| Marketplace | **Core** | The ecosystem/extensibility story (D-010, D-013) is a differentiator, not infrastructure. |
| Tenancy (Organization, Team, Project, Environment) | **Supporting** | Necessary and NEXUS-shaped (D-016), but multi-tenancy itself isn't the differentiator — what you can *do* inside a tenant is. |
| Identity | **Supporting** | Necessary; WSO2 IS as default (D-017) is itself an acknowledgment this is a solved-problem space NEXUS configures rather than innovates on. |
| Incidents | **Supporting** | Necessary for operability; the correlation logic is NEXUS-specific but not why anyone chooses NEXUS. |
| Infrastructure Provisioning | **Supporting** | Necessary once NEXUS provisions its own compute (D-022), and NEXUS-shaped in *how* it does so — but provisioning a VM or cluster isn't itself the differentiator; what NEXUS does with the compute once it exists is. |
| Resource Manager | **Generic** | A generic desired-state reconciliation engine (D-009) — the pattern is well-understood (this is what Kubernetes controllers, Terraform, and Crossplane all are); NEXUS's version is scoped to its own Resource envelope but isn't inventing the pattern. |
| Action API / Policy / Audit | **Generic** | A command-routing-plus-RBAC layer; the pattern (API gateway + policy engine) is well-understood, even though *what* it routes to is NEXUS-specific. |
| Resource Graph | **Generic** | Graph-of-relationships is a solved problem (this is what ARM, Backstage's Catalog, and any graph database already do). |
| Observability | **Generic** | Explicitly orchestrating existing tools (Prometheus/Grafana/OpenSearch) rather than replacing them — stated back in the original PRD framing and never contradicted since. |

**Why this matters:** Core subdomains are where hand-crafted domain
modeling below (aggregates, invariants) earns its cost. Generic
subdomains are candidates for "buy or adopt an existing pattern
faithfully" rather than novel design — over-designing them is wasted
effort; under-designing the Core ones is where real risk lives.

---

## 3. Bounded contexts (business subdomains only)

Generic subdomains (Resource Manager, Action API, Resource Graph,
Observability) are **not** listed as bounded contexts below — they're
shared infrastructure every context uses, the same way every context
uses a database driver. They don't have their own ubiquitous language or
business invariants; they have technical ones. Section 5 covers them as
infrastructure instead.

### 3.1 Tenancy
- **Aggregates:** `Organization`, `Team`, `Project`, `Environment` — four
  separate aggregate roots, not one large `Organization` aggregate with
  the others as internal entities. Creating a Project doesn't require
  locking the whole Organization; they relate by `organizationId`
  reference, not by containment-in-memory.
- **Invariants enforced in-transaction:** a Team/Project/Environment's
  `organizationId` is immutable once set (D-016); Environment's
  `projectId` is immutable; RBAC scope resolution (Core Resource Model,
  Section 7) never needs to cross an Organization boundary.
- **What's referenced, not owned:** `Plan/Tier` (owned conceptually by
  the future Product/Billing subdomain, not built yet per D-014).

### 3.2 Identity
- **Aggregates:** `Identity Provider` (config, per Organization), stable
  `User` identity.
- **Invariants:** a `userId` is immutable and Organization-independent —
  this is precisely *why* Identity is its own context rather than part
  of Tenancy: a User can belong to multiple Organizations (D-016), so
  User identity cannot be transactionally scoped to any one Organization
  aggregate.
- **Relationship to Tenancy:** Organizations reference `identityProviderId`
  configuration; Tenancy never owns a `User` record itself, only
  Role Assignments that reference a `userId`.

### 3.3 Workloads *(divergence from the Blueprint's preview list — see note)*
- **Aggregates:** `Application`, `Database` — each its own aggregate
  root, each independently transactional.
- **Invariants:** an Application's `managementMode` transition
  (D-011) and its `spec`/`status` consistency (Core Resource Model,
  Section 2) are enforced within the Application aggregate's own
  transaction. A Database's provisioning state is equally
  self-contained.
- **Note on Deployment:** the Blueprint's Section 1 preview listed
  "Deployment" as its own likely bounded context. Applying the
  aggregate-ownership test changes that conclusion: Deployment Engine
  owns no aggregate (Blueprint, Section 2 — "owns nothing at the
  Resource level"). It's a **domain service inside the Workloads
  context** — it mutates Application/Database `status` on behalf of
  their aggregates, the same way a domain service in classic DDD
  performs an operation that doesn't itself have identity or state. This
  isn't a correction of the Blueprint (which never claimed Deployment
  owned anything) — it's DDD analysis confirming what ownership already
  implied.

### 3.4 Configuration & Secrets
- **Aggregates:** `Configuration Pack`, `Secret`, `Certificate`,
  `Configuration Profile` — four aggregate roots. A Configuration Pack
  referencing several Secrets does not mean modifying the Pack and its
  Secrets happens in one transaction; the Pack holds *references*
  (Core Resource Model, Section 4 — Reference relationship type), and
  each Secret's own lifecycle (e.g. rotation) is independently
  transactional.
- **Invariants:** a Secret's raw value never leaves this context — not
  even in an event payload (D-007). `SecretRotated` carries the fact of
  rotation, never the new value.

### 3.5 Marketplace
- **Aggregates:** `Marketplace Item` (catalog listing), `Installation`.
- **Invariants:** installing an item is **not** one transaction spanning
  every Resource it produces. It's a saga: the Installation aggregate
  tracks overall progress; each produced Resource (an Application, a
  Database, a Secret) is created via its own owning context's own
  Platform Action and its own transaction. If step 3 of 5 fails, the
  Installation moves to a `partially-failed` state — it does not roll
  back Resources already committed in other contexts, because those
  transactions already completed independently and correctly per their
  own rules. Compensating actions (cleanup), not rollback, are how
  failure is handled here.

### 3.6 Incidents
- **Aggregates:** `Incident`.
- **Invariants:** an Incident's correlation to the Resource(s) it
  references is by ID (via the Resource Graph, a query, not a
  transactional join) — Incident lifecycle transitions (D-008's
  `IncidentOpened` → ... → `IncidentResolved`) are self-contained to the
  Incident aggregate itself.

### 3.7 AI
- **Aggregates:** `AI Agent` — deliberately thin. The AI Agent aggregate
  is essentially an identity plus policy defaults; it holds no business
  state of its own. All the interesting state it reasons about (Resource
  `status`, logs, events) belongs to other contexts and is read via
  Queries (Blueprint's communication rules), never held or duplicated
  inside the AI context.

### 3.8 Infrastructure Provisioning
- **Aggregates:** `Cluster`, `Virtual Machine` — each its own aggregate
  root (D-022).
- **Invariants:** provisioning credentials never appear in either
  aggregate's own `spec` (Configuration & Secrets Service owns them,
  D-007/D-020). A Cluster/VM's `driftStatus` is meaningful — reconciled
  the same way Application/Database are
  (`INFRASTRUCTURE_PROVISIONING_PROVIDER_CONTRACT.md`, Section 3).
- **Relationship to Workloads:** a Cluster this context provisions
  becomes the target Deployment Engine's Deployment Provider (D-004)
  subsequently operates against — a reference relationship (Core
  Resource Model, Section 4), not containment. Workloads doesn't own or
  provision Clusters; it only targets ones this context already
  created.

---

## 4. Context map

Integration between the contexts above is overwhelmingly **Published
Language** (DDD's term for integration via a well-defined, versioned
shared format) — here, that shared format is the domain event catalog
established by D-008 and extended per-kind by the Core Resource Model
(Section 5.2). No context reaches into another's database or aggregate
directly; they only see each other's published events and read-only
query surfaces (Blueprint's communication rules).

```
Tenancy ──(published events: OrganizationCreated, ProjectCreated)──▶ Workloads
Identity ──(published events: UserAuthenticated)──▶ Tenancy, Action API
Workloads ──(published events: ApplicationCreated/Deleted)──▶ Configuration & Secrets
Configuration & Secrets ──(published events: SecretRotated, ConfigPackUpdated)──▶ Workloads
Workloads ──(published events: DeploymentFailed)──▶ Incidents
Marketplace ──(saga: issues commands into)──▶ Workloads, Configuration & Secrets
All contexts ──(read-only queries)──▶ Resource Graph, Observability (generic infrastructure)
AI ──(read-only queries + policy-checked commands via Action API)──▶ all contexts
```

The one non-event relationship is **Marketplace → {Workloads,
Configuration & Secrets}**, which is Customer/Supplier via direct
Platform Action invocation (a saga issuing commands), not Published
Language — because Marketplace genuinely needs to *cause* things to
happen in a sequence, not just react to what already happened.

---

## 5. Generic infrastructure (not bounded contexts, but load-bearing)

- **Resource Manager:** provides the base envelope and reconciliation
  substrate every aggregate above is built on. Analogous to an ORM plus
  a reconciliation controller — technical infrastructure, not a business
  context with its own invariants beyond "the envelope is well-formed."
- **Action API / Policy / Audit:** command routing and RBAC — every
  context's Platform Actions pass through it, but it has no domain
  concepts of its own beyond Role/Role Assignment (which are arguably
  Tenancy-adjacent, included here for simplicity since they're
  cross-cutting by nature).
- **Resource Graph:** owns edges only (Blueprint, Section 2) — a
  read-model over relationships every context's aggregates participate
  in, never a source of business truth itself.
- **Observability:** orchestrates existing tools; genuinely no NEXUS-
  specific domain model.

---

## 6. Transactional boundary summary

**One rule:** a transaction never spans more than one aggregate
instance. Cross-aggregate and cross-context consistency is always
eventual, mediated by events or sagas — never by a distributed
transaction.

This has one concrete, checkable consequence for every future subsystem
document: if a proposed operation seems to require modifying two
aggregates atomically, that's a signal the aggregate boundary is drawn
wrong, or the operation actually needs to be modeled as a saga (like
Marketplace installation, Section 3.5) rather than a single command.

---

## 7. Additional modeling rules

**Not every Resource is an Aggregate Root.** Resource (Core Resource
Model, D-006) is a platform concern — the common envelope every kind
shares. Aggregate is a DDD concern — a transactional consistency
boundary. Most Resource kinds in Sections 2–3 are also Aggregates
(Application, Database, Secret, Organization, etc.), but not all: a
Relationship Edge (Resource Graph), an Audit Record (Action API), and a
Telemetry Sample (Observability) are Resources or resource-adjacent
constructs, but hold no independent identity worth protecting with its
own transactional boundary — they're derived data or append-only
records, not Aggregates.

**ID ownership.** Only an aggregate's owning context generates its
canonical identifier — only Tenancy generates `organizationId`; only
Workloads generates `applicationId`; and so on for every Canonical
Identifier in the Glossary. Every other context may reference that ID,
but never generates one on another context's behalf, even when
convenient. Marketplace's saga (Section 3.5) references the
`applicationId` that Workloads generated for the Application it caused
to be created — it never invents that ID itself.

**Domain Events vs. Integration Events.** Worth distinguishing
explicitly, since they evolve independently:
- A **Domain Event** (e.g. `ApplicationCreated` as raised inside
  Workloads) may carry the full internal aggregate state and is only
  meaningful within its own context.
- The **Integration Event** published on D-008's event bus is a
  deliberately minimal, versioned projection — for `ApplicationCreated`,
  something like `{applicationId, organizationId, timestamp,
  eventVersion}`, never the full Application aggregate. Every consumer
  named in Section 4's context map only ever sees Integration Events.
  This is what lets Workloads change its internal Application aggregate
  shape without breaking every other context subscribed to
  `ApplicationCreated`.

---