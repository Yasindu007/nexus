# NEXUS — Marketplace (Service Specification)

**Layer:** Services (eighth and final planned document — builds on
`DDD.md` Section 3.5's saga model, `CONTROL_PLANE_SPEC.md`, and every
other Services document, since orchestrating them is this service's
entire job)

Follows `SERVICE_SPEC_TEMPLATE.md`.

---

## 1. Purpose

Orchestrates installing a Marketplace Item (D-010) as a saga (DDD,
Section 3.5) — composing existing Platform Actions across Workloads and
Configuration & Secrets exactly as any other caller would. Owns very
little beyond the catalog and the saga's own progress tracking.

## 2. Responsibilities

- Own the Marketplace Item catalog (publish, list, search).
- Own Installation: track a saga's progress against a Marketplace
  Item's ordered step list.
- Invoke each step as an ordinary Platform Action through the Control
  Plane — `CreateDatabase`, `CreateSecret`, `CreateConfigurationPack`,
  `DeployApplication`, in whatever order the Item's manifest specifies —
  no privileged or alternate invocation path.
- On step failure, mark the Installation `partially-failed` and stop —
  apply compensating cleanup only if separately instructed
  (`UninstallMarketplaceItem`), never automatic rollback (DDD, Section
  3.5's decision, restated as this service's own invariant in Section
  14).

## 3. Non-responsibilities

| Owns | Never owns |
|---|---|
| The Marketplace Item catalog | Any Resource an installation produces — Application, Database, Secret, Configuration Pack all remain owned by their respective services (D-010's "produced-by" clarification) |
| Installation saga state and step ordering | Reconciliation of produced Resources — their own Reconcilers, untouched by Marketplace |
| Compensating cleanup orchestration | Billing/payment (D-014 — explicitly out of scope platform-wide) |
| — | Capability Provider registration — a Marketplace Item of the Capability Provider kind gets registered with the Capability Registry (D-013), Marketplace doesn't own that registry itself |

## 4. Owned Resources

**Marketplace Item** — `spec`: kind (Infrastructure Service / Business
Module / Complete Application / Capability Provider, D-010), a manifest
describing the ordered Platform Actions an installation invokes.
Non-reconcilable — a catalog listing, no infrastructure to drift
against.

**Installation** — `spec`: reference to the Marketplace Item and the
target Organization/Project/Environment. `status`: its own `phase`
vocabulary (following the precedent Operation and Incident both already
set for kinds whose lifecycle doesn't fit the generic default —
Core Resource Model, Section 2.3): `Pending → InProgress → Succeeded |
PartiallyFailed | Failed`, plus `Uninstalling → Uninstalled |
UninstallPartiallyFailed`. Also tracks the list of `resourceId`s each
completed step produced.

## 5. Owned Platform Actions

| Action | Risk tier | Long-running? |
|---|---|---|
| `PublishMarketplaceItem` | Low | No |
| `InstallMarketplaceItem` | Medium | Yes — it's a multi-step saga; returns an Operation (D-021) whose progress percentage corresponds to completed steps |
| `UninstallMarketplaceItem` | Medium | Yes |

## 6. Published / Consumed Events

**Publishes:** `MarketplaceItemInstalled`, `MarketplaceItemUninstalled`
(Blueprint, Section 2).

**Consumes:** nothing required for orchestration itself. Each saga step
is an ordinary synchronous (or Operation-tracked) Action invocation —
Marketplace awaits each step's own completion directly rather than
subscribing to events to advance its own state machine. This is
simpler than event-driven orchestration and doesn't need to be anything
else.

## 7. Public Queries

`GetMarketplaceItem`, `ListMarketplaceItems`, `GetInstallation`
(progress and produced-resource list).

## 8. Persistence

Relational OLTP Database contract (System Architecture, Section 7.2) —
standard, no nuance beyond what every other non-reconcilable kind
already uses.

## 9. Reconciliation

**N/A — and worth distinguishing precisely why.** Installation's
step-by-step progress *looks* similar to Resource Manager's
Reconciliation Contract (both are multi-step state machines), but
they're different patterns: the Reconciliation Contract is a continuous
convergence loop that can run indefinitely, re-diffing `spec` against
`status` forever. A saga is one-shot and forward-only, with compensation
on failure instead of infinite retry-toward-convergence. Installation
does not implement `Observe/Diff/Plan/Apply/Verify` — conflating the two
patterns would be a real design error, not just an imprecise word
choice.

## 10. External Dependencies

The Control Plane (every step is invoked through it) and, transitively,
whichever service owns each step's target Resource kind — but only
transitively: Marketplace has no direct dependency on Deployment Engine
or Configuration & Secrets Service's internals, only on the Platform
Actions they've published, the same decoupling every other caller gets.

## 11. Failure Modes

| Failure | Behavior |
|---|---|
| A saga step fails | Installation → `partially-failed`; already-succeeded steps' Resources remain, independently owned and functioning (DDD, Section 3.5) — no automatic rollback. |
| Uninstall partially fails | Installation → `uninstall-partially-failed` — symmetric handling to install failure. |
| Worker crash mid-saga | Resumes from the next *unexecuted* step on restart, never re-executes a step that already succeeded — guarded by idempotency keys (API Standards, Section 5), the same pattern Resource Manager's reconciliation crash-recovery already established for a different kind of loop. |

## 12. Security

Marketplace never invokes a saga step with privilege beyond what the
original caller (human or AI) was actually authorized for. This is
worth stating as its own explicit invariant (Section 14) rather than
assuming it's obvious — a saga orchestrator is exactly the kind of
component an implementer might be tempted to run under an elevated
service account "to make installs just work," which would silently
violate Interface Parity (D-002) and the Policy Engine's authority over
every Action (D-012).

## 13. Performance

Saga steps with dependencies (a Configuration Pack referencing a Secret
that must exist first) are necessarily sequential; independent steps
could in principle run in parallel. Not designed in detail here — a
plausible optimization, not a v0.1 correctness requirement.

## 14. Service Invariants

1. Marketplace never invokes a step's Action with privilege beyond what
   the original caller was authorized for.
2. A Marketplace Item's catalog listing outlives any Installation of it
   — deleting an Installation never deletes the catalog listing, and
   publishing a new catalog version never retroactively affects existing
   Installations.
3. Installation never performs automatic rollback — only forward
   compensating cleanup, and only when explicitly invoked.
4. A saga step already marked succeeded is never re-executed, even after
   a crash and resume.

## 15. Future Extensions

Parallel execution of independent saga steps (Section 13). Versioned
Marketplace Item releases and an `UpgradeMarketplaceItem` Action for
installations already in place — plausible, not designed now. Billing
integration — explicitly deferred by D-014, platform-wide.

---
