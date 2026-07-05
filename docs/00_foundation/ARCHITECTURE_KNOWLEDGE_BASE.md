# NEXUS — Architecture Knowledge Base (AKB)

> This is the entry point, not a replacement for the other core
> documents. It exists so anyone (human or AI) can get oriented in one
> read, then go deep in the source-of-truth files:
> `ARCHITECTURAL_PRINCIPLES.md`, `DECISION_LOG.md`, `GLOSSARY.md`,
> `OPEN_QUESTIONS.md`.
>
> **Status: Draft — not frozen.** Glossary and Core Resource Model are
> still in progress. Do not treat anything here as more final than the
> source documents it summarizes.

---

## 1. What NEXUS is

> NEXUS is an AI-native, application-first, cloud-agnostic Internal
> Developer Platform that unifies deployment, operations, observability,
> security, and platform engineering into a single operating system for
> modern applications.

It started as "a local Azure Portal" and outgrew that framing. NEXUS
draws inspiration from platforms such as Azure Resource Manager,
Backstage, Rancher, and Crossplane, while remaining an independent,
application-first platform with its own architecture — AI as a
first-class operating interface, not a bolted-on assistant.

**Who it's for:** Both internal teams (you, your own projects) and,
eventually, external customers (SaaS) — decided as multi-tenant from day
one (D-003), with the commercial SaaS surface (billing, self-serve
signup, compliance certs) deliberately deferred past v1 (D-014).

---

## 2. The five load-bearing decisions

Out of 19 logged decisions, five are the ones everything else hangs off
of. If any of these were wrong, a lot downstream would need to be
revisited:

| # | Decision | One-line consequence |
|---|----------|----------------------|
| D-005 | Application-First | The Application, not the K8s object, is what users/AI/UI operate on |
| D-002 | Interface Parity | Dashboard and AI are equal; both call the same Action layer |
| D-009 | Desired-State Model | NEXUS's own model is authoritative; K8s manifests are derived |
| D-006 | Common Resource Model | Every object shares one envelope — RBAC/audit/eventing work uniformly |
| D-019 | Platform Action Model | No state change happens outside a named, audited, RBAC-checked Action |

Everything else (multi-tenancy, AI autonomy, extensibility, identity,
marketplace) is built as a refinement or application of these five.

---

## 3. The domain hierarchy (Glossary, in progress)

```
Organization  (tenant boundary, D-003/D-016)
 └── Team              (permission grouping, one per Org)
 └── Project            (body of work, one per Org)
      └── Environment    (deployment context: dev/staging/prod)
           └── Application  (the primary unit of management, D-005)
                ├── managementMode: Platform-Managed | Expert-Managed | Observed-Only  (D-011)
                └── driftStatus: in-sync | drifted  (D-001)
```

Every node in this tree — plus Databases, Secrets, Marketplace Items,
Capability Providers, Incidents, AI Agents — is a **Resource** (D-006):
one common envelope for identity, tenant scope, ownership, and audit,
and a node in the **Resource Graph** (D-018).

**Defined in the Glossary (complete — v1 core vocabulary, 18 terms):**
Resource, Organization, Team, Project, Environment, Application,
Platform Action, Capability Provider, Deployment Provider, Identity
Provider, Placement Policy, Resource Graph, RBAC/Role, Plan/Tier,
Configuration Pack, Marketplace Item, Incident, AI Agent. Every entry
now also carries a **Canonical Identifier** (e.g. `applicationId`,
`organizationId`) so API, database, events, and audit all use the same
field names from the start.

---

## 4. How the platform actually works (the mental model)

**A user (or the AI, on their behalf) wants to deploy something.**
1. They provide a source: Git repo, OCI image, Helm chart, or raw K8s
   YAML (D-011).
2. This becomes an **Application** — Git/OCI/Helm → Platform-Managed;
   raw YAML → Expert-Managed. Either way, it's deployed via a named
   **Platform Action** (`DeployApplication`, D-019), never any other
   path.
3. The Resource Manager reconciles NEXUS's desired-state model into
   real infrastructure (D-009) — today, Kubernetes; the model is
   written to not assume that forever (D-009's future-facing note).
4. Every state change emits a domain event (`DeploymentStarted`,
   `DeploymentSucceeded`, D-008) that Notifications, the Incident
   Engine, Audit, and AI all subscribe to independently.
5. If infrastructure drifts from what NEXUS applied — someone runs
   `kubectl delete` directly — the Resource Manager detects it and
   surfaces or reconciles the drift (D-001). It never pretends nothing
   happened.

**Where AI fits in:** the AI is not a wrapper around the dashboard — it
calls the exact same Platform Actions (D-002). What it's *allowed* to
execute is resolved per-Action, per-environment, per-organization policy
(D-012) — e.g. auto-restart allowed in Development, approval required in
Production — using the same RBAC/policy engine every other caller uses.
When the AI needs facts, it follows a strict hierarchy: live platform
state → Configuration Service → Knowledge Base → docs → RAG → model
reasoning, and never guesses (Ground Truth Hierarchy principle).

**Where extensibility fits in:** third-party integrations (cloud
providers, DNS, notification channels, backup) are **Capability
Providers** (D-013) — backend and AI-tool surfaces only in v1, UI
extension deliberately deferred because sandboxing untrusted frontend
code is a materially harder, separate problem. Identity itself is
modeled the same way (D-017): WSO2 Identity Server by default, or
federate an external IdP — identity is a Provider, not a special case.

**Where multi-tenancy fits in:** every Organization gets namespace
isolation by default, with dedicated-cluster isolation available as a
policy-resolved placement outcome (D-015) rather than a hardcoded rule —
*which* plans/attributes trigger dedicated placement is left as an open
business decision (OQ-002), but the mechanism is settled.

---

## 5. Governing philosophy (full list in `ARCHITECTURAL_PRINCIPLES.md`)

Application First · Interface Parity · Everything is a Resource ·
Progressive Disclosure · Platform Owns Configuration · Reconciliation
Over Assumption · Event-Driven State, Synchronous Commands · Multi-Tenant
by Construction · Cloud Agnostic · Security by Default · Capability, Not
Category · Supported ≠ Authoritative · Ground Truth Hierarchy (AI) ·
Observable by Default · Composition over Special Cases · Stable Internal
Identity.

These are meant to be more durable than any individual decision — if a
future decision seems to violate one of these, that's a stop-and-write-
an-ADR signal, not something to quietly work around.

---

## 6. What's still genuinely open

Only two items left in `OPEN_QUESTIONS.md`, both intentionally:

- **OQ-002** — which specific business rules trigger dedicated-cluster
  placement (pure pricing/business policy, doesn't block architecture).
- **OQ-014** — AI knowledge source design in full detail (the guiding
  principle exists; the full design belongs in the AI Platform Design
  document, not here).

---

## 7. Governance state

**Foundation Frozen — v1.0.** See `ARCHITECTURE_VERSION.md`. The
repository now has two layers:

- **Foundation** (frozen — change only via ADR + version bump):
  `ARCHITECTURAL_PRINCIPLES.md`, `DECISION_LOG.md`, `GLOSSARY.md`, this
  AKB.
- **Design** (expected to evolve as it's written): Core Resource Model,
  Platform Blueprint, System Architecture, DDD, API Standards, and every
  subsystem spec after that.

Design documents build *on* the Foundation — they don't redefine it. If
writing one surfaces a genuine need to change a Principle, Decision, or
Glossary term, that stops the document: propose an ADR, don't silently
redefine it in place. See `ARCHITECTURE_REVIEW_CHECKLIST.md` for the
concrete checks.

**A fourth category, for later:** once subsystems are actually built,
runbooks, incident playbooks, upgrade/backup procedures, and SRE guides
will form an **Operational** layer — distinct from Design documents,
since they describe how to run the built system rather than how it's
architected. The repo's `docs/05_operations/` folder already anticipated
this; nothing to create yet, just noting the category exists so it
doesn't get mixed into Design work later.

- Documentation order from here: **Glossary (done) → Core Resource Model
  → Platform Blueprint → System Architecture → DDD → API Standards →
  Configuration & Secrets Service → Resource Manager → Deployment Engine
  → AI Platform → Incident Engine → Marketplace → UX → Infrastructure →
  Security → Implementation Roadmap.**

---

## 8. My honest assessment as Chief Architect

**What's genuinely strong:** the decisions consistently reference and
build on each other instead of introducing competing concepts — D-011's
`managementMode`, D-013's Capability Provider, D-015's placement policy,
and D-017's Identity Provider are all the *same underlying pattern*
(pluggable providers/policies instead of hardcoded special cases)
applied four times. That's a real sign of a coherent architecture, not
four unrelated good ideas.

**The risk I'd flag before you write another document:** this is now
the architecture of a genuine platform product — multi-tenant SaaS,
AI-native, extensible, with its own identity system, marketplace, and
resource graph. That's a lot of surface for one person or a small team
to actually build, even with the scope discipline already applied
(SaaS billing deferred, UI plugins deferred, business policy questions
left open). The architecture is right-sized for what NEXUS *should
eventually be* — it is not yet right-sized for what a *v1 you can
actually ship* looks like. Nothing needs to change architecturally for
this, but I'd strongly recommend that when we get to the Implementation
Roadmap document, we explicitly slice a minimal vertical (e.g.: one
Organization type, one deployment source, namespace-isolation only,
recommend-only AI, zero Marketplace, zero Capability Providers beyond
the K8s Deployment Provider) as literal v0.1, rather than trying to
build all 19 decisions' worth of surface simultaneously. The Decision
Log gives you permission to build incrementally without contradicting
the architecture — use it.

**The other thing worth naming:** we've made a lot of the "shape"
decisions (how things relate, what patterns to reuse) but very few
concrete technology decisions beyond WSO2 Identity Server. That's
appropriate for this stage, but the Platform Blueprint and Infrastructure
documents will need to actually pick a language/framework for the
control plane, a database, a graph storage strategy for D-018, and a
message broker for D-008 — those choices haven't been made yet and
aren't implied by anything decided so far.

---

## 9. Platform Layers

**Superseded by `PLATFORM_BLUEPRINT.md`, Section 0 ("Runtime
layering").** The Blueprint's version is more precise — notably, it
correctly places the Action API as horizontal Control Plane middleware
rather than a vertical service — and is the one to treat as current.
This section is intentionally left as a pointer rather than a duplicate
diagram, to avoid the two drifting out of sync.

**Deferred, not forgotten:** `ARCHITECTURAL_PATTERNS.md` (cataloguing
recurring patterns already in use — Provider, Policy, Resource, Action,
Reconciliation, Event, Registry) is a reasonable future document, but
per the governance caution above, it doesn't earn its place until it
either defines a concrete subsystem or removes ambiguity blocking
implementation. Right now the patterns are legible enough from the
Decision Log itself. Revisit if that stops being true.

