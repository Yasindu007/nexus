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

- Own Incident: creation, correlation, lifecycle.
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

`Incident` only (Glossary). `spec`: minimal — target Resource
reference(s), trigger signal(s). `status`: `phase` uses its own
vocabulary (`Open → Acknowledged → Investigating → Resolved | Closed`,
following the same precedent Operation set for kinds whose lifecycle
doesn't fit the generic default, Core Resource Model Section 2.3),
`conditions` may include a `RootCauseAvailable` condition once AI
Platform's analysis completes.

## 5. Owned Platform Actions

| Action | Risk tier | Long-running? |
|---|---|---|
| `OpenIncident` | Low | No |
| `AcknowledgeIncident` | Low | No |
| `ResolveIncident` | Low | No |
| `LinkExternalTicket` | Low | No |

`OpenIncident` is invoked by Incident Engine's own correlation logic,
not typically by a human — but it's still an ordinary Platform Action
(Section 11's invariant #1), never a bypass of the Action layer just
because no human clicked anything.

## 6. Published / Consumed Events

**Publishes:** `IncidentOpened`, `IncidentAcknowledged`,
`IncidentResolved` (already named in D-008's original examples).

**Consumes:** `DeploymentFailed` (Deployment Engine), drift-detection
signals (Resource Manager). Observability's alerting/anomaly detection
(named as that service's own Future Extension) would be a future
trigger source here too — not required for the Vertical Slice, which
only needs `DeploymentFailed` to close its Step 10 loop.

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

## 10. External ITSM integration, modeled as a Provider

Per D-013's established pattern: ServiceNow, Jira, PagerDuty, Linear, or
GitHub Issues are each a Capability Provider kind (an "ITSM Provider"),
registering capabilities like `CreateExternalTicket`,
`UpdateExternalTicket`, `CloseExternalTicket`. Incident Engine calls
whichever is configured, exactly the way Deployment Engine calls
whichever Deployment Provider is resolved — NEXUS owns Incident; it
never owns ITSM. This is deliberately a thin integration point, not a
redesign of Incident around any particular external system's data
model.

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

1. Incident creation is always a Platform Action (Section 5), even when
   system-triggered — never a direct write bypassing the Action layer.
2. Incident Engine never fabricates a root cause. If AI Platform can't
   produce one (per that service's own "never guess" invariant), the
   Incident shows evidence without a manufactured root-cause field.
3. Signals correlating to the same underlying failure produce one
   Incident, not duplicates.
4. An Incident's RBAC visibility is bounded by the visibility of the
   Resources it references — never broader.
5. External ITSM sync failure never blocks or degrades the internal
   Incident lifecycle (Section 12).

## 15. Future Extensions

Automated remediation ("suggest a fix, get approval, execute it") —
genuinely just composition of AI Platform's proposal + D-012's policy
tiers + an ordinary Platform Action, but the full approval workflow
isn't designed here. Anomaly-detection-triggered correlation — depends
on Observability's own deferred alerting work. Concrete ITSM Provider
implementations (ServiceNow, Jira, PagerDuty, Linear, GitHub Issues) —
Technology tier.

---
