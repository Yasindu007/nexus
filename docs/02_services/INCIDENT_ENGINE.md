# NEXUS — Incident Engine (Service Specification)

**Layer:** Services (seventh document — builds on `OBSERVABILITY.md`,
`RESOURCE_GRAPH.md`, `AI_PLATFORM.md`)

Follows `SERVICE_SPEC_TEMPLATE.md`. Write-short applies doubly here —
per its own preview in this repository's discussion, this service
should coordinate, not accumulate.

---

## 1. Purpose

Correlates signals from Observability and Resource Manager into
Incidents requiring attention, using Resource Graph to scope what's
related and AI Platform to propose root cause — owning almost nothing
beyond the Incident aggregate itself.

## 2. Responsibilities

- Own Incident: creation, correlation, lifecycle. Two equally first-class
  creation paths, not one primary and one incidental: **system-
  correlated** (from `DeploymentFailed`, drift signals, etc., Section 6)
  and **manually-reported** (a human or AI directly invoking
  `OpenIncident` for something the platform didn't detect on its own —
  a support request, an internal ops task, anything a team wants
  tracked). This is what makes Incident Engine function as a general
  ticketing system, not just an auto-correlation pipeline.
- Consume failure/drift signals (`DeploymentFailed`, drift-detection
  events) and correlate them into an Incident rather than treating every
  signal as a separate one (Section 11's deduplication requirement).
- Use Resource Graph to determine which Resources an Incident is scoped
  to (Blueprint, Section 2's original framing — "references any Resource
  via the Resource Graph").
- Request root-cause analysis from AI Platform the same way any caller
  would — through the Control Plane, no privileged channel — and attach
  the result as evidence, never as a guaranteed field (Section 9).
- Optionally sync to an external ITSM system via a pluggable Capability
  Provider (Section 10) — never a hard dependency.

## 3. Non-responsibilities

| Owns | Never owns |
|---|---|
| The Incident aggregate and its lifecycle | Resource state, telemetry, or graph edges — all queried, never duplicated |
| Correlation/deduplication logic | Notification dispatch mechanics (Notification Service, Blueprint Section 2 — already consumes `IncidentOpened` independently) |
| Severity assessment | Root-cause *reasoning* itself — delegated to AI Platform; Incident Engine requests it and stores the result, doesn't produce it |
| Optional external ITSM sync state | Remediation *execution* — a suggested fix is executed via an ordinary Platform Action, invoked like any other caller, never a special Incident Engine capability |

## 4. Owned Resources

`Incident` only (Glossary). `spec`: target Resource reference(s),
trigger signal(s) (system-correlated) *or* a manually-provided
description (human/AI-reported — see Section 2's note on creation
paths), plus `priority` (Low/Medium/High/Critical), mutable via the
generic `UpdateResource` primitive (`RESOURCE_MANAGER.md`, Section 5)
like any other simple field change — no bespoke Action needed just to
re-prioritize. `status`: `phase` uses its own vocabulary (`Open →
Acknowledged → Investigating → Resolved | Closed`, following the same
precedent Operation set for kinds whose lifecycle doesn't fit the
generic default, Core Resource Model Section 2.3), `conditions` may
include a `RootCauseAvailable` condition once AI Platform's analysis
completes. Also accumulates a `comments` list — each entry attributed to
a `userId` or `aiAgentId` and timestamped, append-only, never edited or
deleted (the same history-immutability discipline `OBSERVABILITY.md`
established for telemetry, applied here to conversation history).

**Deliberately not a new Resource kind:** a Comment doesn't get its own
Glossary entry or Canonical Identifier — it's composed as part of the
Incident it belongs to, not an independently-addressable Resource. It
doesn't need its own RBAC or audit trail beyond the Incident's, so
giving it one would be exactly the kind of special-casing "Composition
over Special Cases" argues against.

## 5. Owned Platform Actions

| Action | Risk tier | Long-running? |
|---|---|---|
| `OpenIncident` | Low | No |
| `AcknowledgeIncident` | Low | No |
| `ResolveIncident` | Low | No |
| `AddIncidentComment` | Low | No |
| `LinkExternalTicket` | Low | No |

`OpenIncident` is invoked either by Incident Engine's own correlation
logic (system-triggered) or directly by a human/AI reporting something
manually (Section 2) — both are equally ordinary Platform Actions
(Section 14's invariant #1), never a bypass of the Action layer just
because no correlation logic was involved.

## 6. Published / Consumed Events

**Publishes:** `IncidentOpened`, `IncidentAcknowledged`,
`IncidentResolved` (already named in D-008's original examples), plus
`CommentAdded`.

**Consumes:** `DeploymentFailed` (Deployment Engine), drift-detection
signals (Resource Manager), and `AlertTriggered` (Observability's Alert
Rules, now specified rather than a deferred Future Extension) — three
independent trigger sources correlated into the same Incident model.

## 7. Public Queries

`GetIncident(incidentId)`, `ListIncidents(filters)`.

## 8. Persistence

Relational OLTP Database contract (System Architecture, Section 7.2) —
Incident is non-reconcilable (Core Resource Model, Section 3 table),
same storage pattern as Organization/Project/Configuration Pack.

## 9. Reconciliation

**N/A.** No infrastructure to drift against — Incident's `status.phase`
changes only through its own Actions (Section 5), never through a
reconciliation loop.

## 10. ITSM: first-party default, external sync optional

Incident Engine's own Incident (ticket creation, comments, priority,
assignment via `ownerId`, lifecycle, RBAC-scoped visibility) **is
itself the default ITSM Provider implementation** — not a gap waiting
for an external tool. Deploying NEXUS gets you a working, free,
open-source ticketing system with no external dependency required. This
is the concrete difference between "NEXUS owns Incident, never ITSM"
(the original scope boundary) and "NEXUS owns Incident, and that's
already a complete-enough ticketing experience on its own" — the
boundary that's actually being preserved is *not* building a full
enterprise ITSM suite (CMDB, formal change-management approval chains,
asset management), which stays explicitly out of scope. A ticket
tracker is not that.

For organizations that already run ServiceNow, Jira, PagerDuty, Linear,
or GitHub Issues and want to keep using them, the same Capability
Provider pattern (D-013) applies: each is a pluggable "ITSM Provider,"
registering `CreateExternalTicket`/`UpdateExternalTicket`/
`CloseExternalTicket`, invoked via `LinkExternalTicket` when configured.
This is genuinely optional — the first-party default is a complete
product without it, not a stopgap.

## 11. External Dependencies

Observability (conditions, logs, events for evidence), Resource Graph
(scoping which Resources an Incident touches), AI Platform (root-cause
analysis, requested like any other caller), optionally an ITSM
Capability Provider (Section 10).

## 12. Failure Modes

| Failure | Behavior |
|---|---|
| AI Platform unavailable during correlation | Incident still opens with raw evidence (conditions/logs/events) — root-cause analysis is enrichment, never a blocking dependency for Incident creation, which is more time-sensitive. |
| ITSM Provider unreachable | Incident's internal lifecycle is entirely unaffected; external sync is marked pending/failed and retried — never blocks or degrades anything internal. |
| Multiple signals from the same underlying failure | Correlated into one Incident by target Resource + overlapping time window — never spawned as separate Incidents per signal (Section 14's invariant #3). |

## 13. Security

An Incident references Resources it doesn't own — its own RBAC
visibility must never exceed the visibility of the Resources it
references (Core Resource Model, Section 7's scope resolution applied
transitively). Without this, an Incident could leak information about a
Resource a caller isn't otherwise authorized to see, just by being
listed as related.

## 14. Service Invariants

1. Incident creation is always a Platform Action (Section 5), regardless
   of whether it was system-correlated or manually reported — never a
   direct write bypassing the Action layer.
2. Incident Engine never fabricates a root cause. If AI Platform can't
   produce one (per that service's own "never guess" invariant), the
   Incident shows evidence without a manufactured root-cause field.
3. Signals correlating to the same underlying failure produce one
   Incident, not duplicates (Section 12).
4. An Incident's RBAC visibility is bounded by the visibility of the
   Resources it references — never broader.
5. External ITSM sync failure never blocks or degrades the internal
   Incident lifecycle (Section 12).
6. Comments are append-only — never edited or deleted after being
   added, the same discipline `OBSERVABILITY.md` applies to telemetry
   history (Section 4's rationale applies equally here: a ticket's
   conversation history is exactly the kind of record that should stay
   trustworthy for later review).

## 15. Future Extensions

Automated remediation ("suggest a fix, get approval, execute it") —
genuinely just composition of AI Platform's proposal + D-012's policy
tiers + an ordinary Platform Action, but the full approval workflow
isn't designed here. Concrete ITSM Provider implementations (ServiceNow,
Jira, PagerDuty, Linear, GitHub Issues) — Technology tier.

---