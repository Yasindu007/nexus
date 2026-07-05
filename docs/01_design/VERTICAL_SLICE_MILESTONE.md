# NEXUS — Vertical Slice Milestone (v0.1)

**Layer:** Design (not frozen — builds on Foundation v1.0 and the Core
Resource Model)

> This is not the Implementation Roadmap. It's a single, deliberately
> narrow walking skeleton — proof that the abstractions in the Decision
> Log actually compose end-to-end before any broader roadmap gets
> planned against them. Every action/resource named below either already
> exists in the Glossary/Decision Log, or is a specific, obviously-implied
> instance of a pattern D-019 already establishes (e.g. naming
> `CreateOrganization` doesn't invent a concept — it instantiates the
> Platform Action pattern for a Resource kind that already exists).

---

## 1. Why this exists

Section 8 of the AKB flagged the real risk directly: the architecture is
right-sized for what NEXUS should eventually be, not yet validated
against what a buildable v0.1 looks like. This document is that
validation target — small enough to actually build, broad enough to
touch nearly every load-bearing decision at once.

## 2. The scenario

1. Create an Organization.
2. Create a Project.
3. Create an Environment.
4. Deploy a simple Go application from a Git repository.
5. Provision a PostgreSQL Database.
6. Create a Configuration Pack bundling that Database's connection info.
7. Inject Secrets (DB credentials) by reference, not raw value.
8. Deploy successfully — Application reaches `status.phase = active`,
   `status.driftStatus = in-sync`.
9. Query the Resource Graph and see the Application correctly connected
   to its Database, Configuration Pack, and Secret.
10. Deliberately break the deployment (wrong DB credential), then ask
    the AI "why is my application failing?" and get a correct answer
    grounded in live state — not a guess.

## 3. Step-by-step mapping

| Step | Platform Action(s) | Resource(s) touched | Decisions/Glossary exercised |
|---|---|---|---|
| 1. Create Org | `CreateOrganization` | Organization | D-003, D-014, D-016, D-017 |
| 2. Create Project | `CreateProject` | Project | D-016 |
| 3. Create Environment | `CreateEnvironment` | Environment | D-016 |
| 4. Deploy app | `DeployApplication` | Application (`spec.source` = Git, `metadata.managementMode = platform-managed`) | D-002, D-005, D-009, D-011, D-019 |
| 5. Provision DB | `CreateDatabase` | Database | D-006, D-009 |
| 6. Create Config Pack | `CreateConfigurationPack` | Configuration Pack | D-007, D-020 |
| 7. Inject Secrets | `CreateSecret` | Secret | D-007, D-020 |
| 8. Reconcile | (system — reconciliation loop, not a user Action) | Application, Database `status` updated | D-001, D-009 |
| 9. Graph query | `GetResourceGraph` (read-only) | Application, Database, Configuration Pack, Secret (as graph nodes/edges) | D-018, Section 4 of Core Resource Model |
| 10. AI diagnosis | AI Agent invokes `GetApplicationStatus`, `GetLogs`, `GetEvents` (read-only) | Application `status.conditions`, logs, events | D-012 (read-only/recommend tier), Ground Truth Hierarchy principle |

This table is also the first real evidence for whether the Core Resource
Model's `spec`/`status`/`conditions` structure (Section 2, Section 5.1)
is actually sufficient — if Step 10 can't get a real answer from
`status.conditions` and logs alone, that's a finding, not a failure.

## 4. The cut list — everything explicitly deferred past this slice

Being explicit about what's *not* here is the actual point of a vertical
slice. None of these are wrong to eventually build — they're just not
required to prove the architecture works.

| Deferred | Why it's safe to cut for v0.1 |
|---|---|
| Marketplace (catalog, install flow) | `CreateDatabase` is a direct Platform Action for this slice; D-010's full install/produced-Resources flow isn't exercised. |
| Capability Provider ecosystem | Exactly one Deployment Provider (shared-namespace K8s) and one database capability (Postgres) exist. No plugin/registration mechanism needed yet. |
| Dedicated-cluster placement tier | Placement Policy (D-015) always resolves to shared-namespace for this slice — the mechanism exists in the model, but only one outcome is wired up. |
| Identity Provider federation | Slice uses the default Identity Provider only. OIDC/SAML federation (D-017) is untested by this milestone. |
| AI autonomy beyond read-only/recommend | D-012's Medium/High-risk approval flows aren't exercised — Step 10 only needs the lowest tier. |
| Full Dashboard UI | CLI/raw API calls are sufficient to prove the Action API and AI-parity (D-002) work identically — a polished Dashboard is separate, later work. |
| Dedicated Resource Graph storage engine | Implement Step 9 with plain relational joins across `metadata`/reference fields. D-018's graph-database-vs-relational-edges choice stays genuinely open until this proves whether joins are even a bottleneck. |
| Expert-Managed / Observed-Only modes | Slice only exercises `platform-managed` (D-011). |
| Incident Engine | Step 10 is answered by the AI querying live status/logs directly, not by a formal `Incident` object — the Incident Engine's correlation logic isn't needed for a single known failure. |
| SaaS surface (billing, self-serve signup) | Already deferred by D-014; this slice doesn't touch it either. |

## 5. Definition of done

The slice is complete when a single scripted flow (CLI or direct API
calls — no UI required) can, unattended:

- [ ] Create Organization → Project → Environment.
- [ ] Deploy the Go application; reach `status.phase = active`,
      `status.driftStatus = in-sync`.
- [ ] Provision the Database and see it reach `status.phase = active`.
- [ ] Create the Configuration Pack and Secret; confirm the Application
      never receives a raw secret value, only an injected resolved one
      (D-007).
- [ ] Query the Resource Graph and get back the correct
      Application–Database–ConfigPack–Secret relationships (Section 4 of
      the Core Resource Model's relationship types).
- [ ] With a deliberately wrong DB credential, ask the AI why the
      Application is failing, and get an answer that correctly cites the
      actual failing condition/log line — not a plausible-sounding guess
      (this is the Ground Truth Hierarchy principle's first real test).

If any step requires inventing a concept not already in the Glossary or
Decision Log to complete, that's a stop-and-write-an-ADR moment (per the
Review Checklist), not a reason to quietly extend this document.

## 6. Non-functional success criteria

The functional checklist (Section 5) proves the steps work. These prove
the *platform* works — a slice that completes but fails any of these has
validated a feature, not the architecture:

- **Auditability:** every Platform Action invoked during the slice
  produces a permanent audit record (D-019) — spot-check this manually,
  don't just trust it happened.
- **Eventing completeness:** every state transition emits its
  corresponding event, including the automatic per-Resource
  `Created`/`Updated` events (D-008, Core Resource Model Section 5.2) —
  not just the action-specific ones.
- **Consistency after reconciliation:** after Step 8, `status` on the
  Application and Database must accurately reflect what's actually
  running. No Resource may report `in-sync` while diverging from live
  infrastructure.
- **Reasonable performance:** the full workflow (Steps 1–9, excluding
  application build time) completes within a target you're comfortable
  calling acceptable for v0.1. Not a hard SLA yet — just a check that
  reconciliation isn't accidentally serialized or poll-based in a way
  that makes this painful to demo.

## 7. Minimal subsystem scope this implies

Not full specs — just the smallest slice of each future Design document
that this milestone requires, to keep the Platform Blueprint honest
about sequencing:

- **Action API / RBAC:** enough to define and invoke the ~9 actions in
  Section 3, with audit logging (D-019) — full policy-tier nuance
  (D-012's Medium/High tiers) not required yet.
- **Resource Manager:** CRUD + reconciliation loop for Organization,
  Project, Environment, Application, Database only.
- **Deployment Engine:** one path — Git source → build → deploy to one
  shared-namespace K8s Deployment Provider.
- **Configuration & Secrets Service:** Configuration Pack + Secret
  creation and reference-injection only; no Certificates or
  Configuration Profiles required for this slice.
- **Resource Graph:** read-only relationship queries via joins; no
  dedicated storage engine yet.
- **AI Platform:** read-only/recommend-only tier only, consuming
  `status.conditions`, logs, and events per the Ground Truth Hierarchy.

---
