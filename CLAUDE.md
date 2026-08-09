# NEXUS — Claude Code Guide

NEXUS is an AI-native, application-first, cloud-agnostic Internal
Developer Platform. You are continuing an existing, unusually rigorous
architecture project — not starting a new one. `README.md` has the
full orientation; this file is the operational rulebook Claude Code
loads automatically.

## Read first, in order

1. `docs/00_foundation/ARCHITECTURE_KNOWLEDGE_BASE.md`
2. `docs/00_foundation/DECISION_LOG.md`
3. `docs/00_foundation/GLOSSARY.md`
4. `docs/00_foundation/ARCHITECTURE_REVIEW_CHECKLIST.md`
5. `docs/00_foundation/OPEN_QUESTIONS.md`

Do this before proposing anything that touches architecture, not just
when asked to.

## Governance (non-negotiable)

- **Foundation is frozen.** `ARCHITECTURAL_PRINCIPLES.md`,
  `DECISION_LOG.md`, `GLOSSARY.md`, and the AKB change only via a new,
  explicitly cross-referenced Decision Log entry — never an in-place
  edit. Use the `decision-log-entry` skill for this; it gates itself
  through `architecture-review-checklist`.
- **Design (`docs/01_design/`) and Services (`docs/02_services/`) are
  soft-frozen.** Amend directly only for a genuine implementation gap
  — run `architecture-review-checklist` first, and don't revisit them
  for speculative reasons.
- **`IMPLEMENTATION_NOTES.md`** is a scratchpad, not architecture. Log
  observations there with `log-implementation-note` as they come up;
  don't let an in-the-moment observation trigger an architecture edit.
  Periodically (end of each numbered implementation stage) run
  `triage-implementation-notes` to reclassify them — only entries
  triaged as a genuine architectural gap ever produce a document
  change, via `decision-log-entry`.
- Never silently redefine a past decision. To revisit one: explain
  why, list alternatives, state the impact, and supersede it with a
  new Decision Log entry — don't edit history.

## Implementation order — don't skip ahead

1. Resource envelope & persistence
2. Control Plane (Action API, Policy Engine, Operation Tracker, Audit Log)
3. Action Catalog
4. Event Bus
5. Resource Manager
6. Resource Graph
7. Configuration & Secrets
8. Deployment Engine
9. One Kubernetes Deployment Provider
10. The Vertical Slice, end-to-end (`docs/01_design/VERTICAL_SLICE_MILESTONE.md`)

Technology-tier decisions (concrete database, broker, secret backend)
are deliberately deferred until after this order is built — don't
introduce a `TECHNOLOGY_DECISIONS.md` or pick a concrete product
ahead of that.

## Go conventions

Implementation language is Go (D-023's reconciliation-loop shape
matches controller-runtime style already assumed by the Resource
Manager and Deployment Engine specs). Standard Go project layout.
Every Resource kind conforms to the base envelope in
`docs/01_design/CORE_RESOURCE_MODEL.md` §2 (identity, tenant scope,
ownership, labels/metadata, status, audit trail) — don't invent a
bespoke shape per kind. Every state change is a Platform Action,
exposed per `docs/01_design/API_STANDARDS.md`'s
`POST .../actions/{type}` convention (e.g.
`POST /applications/{applicationId}/actions/deploy`) — no business
logic implemented directly in a handler that bypasses this.

## Architectural guardrails (apply to every change, not just new steps)

NEXUS is application-first and cloud-agnostic; Kubernetes is the execution
layer underneath it, not the model itself. Before changing anything:

- Respect existing architectural decisions and abstractions. Don't bypass a
  NEXUS abstraction by coupling application/business logic directly to
  Kubernetes, a specific cloud provider, Terraform, Helm, or another
  implementation detail unless the existing architecture explicitly calls
  for it at that layer (e.g. inside a Deployment Provider implementation
  itself).
- The Application desired-state model is authoritative — infrastructure and
  runtime resources are derived/reconciled from it, never the reverse.
- Preserve: provider abstraction boundaries, reconciliation patterns,
  multi-tenant isolation, security-by-default, interface/API contracts,
  cloud-agnostic design, existing error-handling conventions, existing
  observability patterns.
- Don't introduce a new abstraction when an existing one already serves the
  purpose — extend or reuse it instead.

## Handling a pasted CodeRabbit (or other external) review

When the user pastes an automated review (CodeRabbit, GitHub, etc.) rather
than running `/code-review`/`/security-review` directly:

- Don't trust the pasted diff/context blindly — tools sometimes attach a
  stale or wrong diff. Pull the actual current diff yourself
  (`git diff`/`gh pr diff`) before triaging findings.
- Check each finding against the **current code on the relevant branch(es)**,
  not just what the review says — it may already be fixed, already be a
  deliberate documented deferral (check the code's own doc comments and
  `IMPLEMENTATION_NOTES.md` first), or not a real issue at all.
- If more than one branch/PR is active at once (e.g. two step branches off
  the same base), a fix made on one branch does **not** automatically exist
  on another — check explicitly (`git diff <branchA> <branchB> -- <file>`)
  rather than assuming parallel work stayed in sync. This bit NEXUS
  concretely: Step 2's CodeRabbit fixes (`fix/step-2-coderabbit-findings`)
  and Step 4's own fixes (`feature/step-4-event-bus`) both independently
  touched `dispatcher.go`/`main.go` and were never reconciled until merge
  time — confirm overlap with a real diff or scratch-merge test before
  telling the user something is "already fixed" or "already merged in."
- Log genuine, fixed findings in `IMPLEMENTATION_NOTES.md` with the same
  disposition format already used there (date, step, observation, category
  guess, then move to Resolved once fixed) — don't leave a triage silently
  undocumented.

## Workflow

- `code-review` skill after every implementation step.
- `security-review` skill is non-optional at: Control Plane (Policy
  Engine/Audit Log — the authZ boundary), Configuration & Secrets
  (real secret handling, WSO2 IS integration), and the Kubernetes
  Deployment Provider (first real cluster credentials/kubeconfig
  handling).
- `verify` skill at the end of every step; it *is* the mechanism for
  the Vertical Slice step itself.
- Use the `Explore` subagent once `services/` has enough code that
  re-reading it all is wasteful (roughly Event Bus/Resource Manager
  onward); read directly before that.
- Use the `Plan` subagent before multi-subsystem steps (Control Plane,
  Deployment Engine) and before the Kubernetes Provider and Vertical
  Slice steps.
