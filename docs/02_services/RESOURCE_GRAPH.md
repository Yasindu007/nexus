# NEXUS — Resource Graph (Service Specification)

**Layer:** Services (fourth document — builds on `RESOURCE_MANAGER.md`
and D-018)

Follows `SERVICE_SPEC_TEMPLATE.md`. Write-short applies: this is
generic infrastructure (DDD, Section 2), not a domain service — it
should be one of the shortest documents in the Services tier.

---

## 1. Purpose

Maintains and serves queries over the relationship graph between all
Resources (D-018), so that search, impact analysis, dependency
visualization, and — critically — the AI Platform's Ground Truth
queries all consume one consistent structure instead of each
reimplementing relationship-tracking independently.

## 2. Responsibilities

- Consume every `<Kind>Created`/`Updated`/`Deleted`/`Archived` event
  (Core Resource Model, Section 5.2) and update graph edges accordingly.
- Classify each edge by relationship type (Core Resource Model, Section
  4): Containment, Reference, or Produced-by.
- Serve traversal queries: "what does this Resource depend on," "what
  depends on this Resource," multi-hop impact analysis.

## 3. Non-responsibilities

| Owns | Never owns |
|---|---|
| Edges — the relationships themselves | Nodes — the Resources being connected, which stay owned by their respective services |
| Traversal query logic | Any Resource's `spec`/`status` content |
| Edge classification (Containment/Reference/Produced-by) | Write access to any Resource — this service is read-only, full stop |

Restated because it's the single most important sentence in this
document, per the Platform Blueprint's own framing when this was first
decided: **the Resource Graph owns edges, not nodes.**

## 4. Owned Resources

None. Edges are not Resources themselves (Core Resource Model, Section
9 already flagged relationship-as-first-class-object modeling as
deferred to this exact document) — see Section 9 below for why this
document still doesn't formalize that.

## 5. Owned Platform Actions

None. This service has no mutating Actions — it's populated entirely by
consuming events (Section 6), never by direct invocation.

## 6. Published / Consumed Events

**Publishes:** nothing (Blueprint, Section 2 — "a query surface, not a
source of change").

**Consumes:** every `<Kind>Created`/`Updated`/`Deleted`/`Archived`
event, platform-wide, without exception — this is the one service where
"consume everything" is correct rather than a scope-boundary violation,
since its entire purpose is a unified projection across all of them.

## 7. Public Queries

`GetResourceGraph(resourceId)`, `GetResourceRelationships(resourceId,
direction, depth)` — both read-only (Blueprint, Section 2). This is the
entire API surface; there is nothing else.

## 8. Persistence

Graph Query Store contract (System Architecture, Section 7.3) —
still an open Technology-tier decision (graph database vs. relational
recursive queries), unaffected by anything in this document.

## 9. Reconciliation

**N/A.** This service has no `spec` to reconcile against — it's a pure
read model, derived entirely from events. There's nothing to detect
drift against; staleness here just means "hasn't processed the latest
event yet," which Section 11 covers.

**On relationship-as-first-class-object (Core Resource Model, Section
9's deferral):** still not designed here, on purpose. The distinction
that mattered — Resource Graph owns edges, not nodes (Section 3) — is
now settled and sufficient for querying. Promoting an edge from "a row
this service maintains" to "a Resource with its own envelope, RBAC, and
audit trail" is a bigger step with no validated need yet (nothing in the
Vertical Slice requires auditing an edge's own history independent of
the Resources it connects). Remains an open future consideration, not
resolved by default just because this is its natural document.

## 10. External Dependencies

Resource Manager (source of truth for every event this service
consumes) — no other dependencies. Notably, no dependency on Deployment
Engine, Configuration & Secrets, or any domain service directly; it only
ever sees their effects through Resource Manager's automatic lifecycle
events.

## 11. Failure Modes

| Failure | Behavior |
|---|---|
| Event consumption falls behind | Graph queries return relationships as of the last processed event — staleness is bounded by the Durable Event Bus's delivery guarantees (System Architecture, Section 7.1), not unbounded. Never returns a wrong answer, only a delayed one. |
| Event delivered twice (at-least-once delivery) | Edge updates are idempotent by construction (applying the same `ApplicationCreated` event twice produces the same edge state) — no special deduplication logic needed beyond ordinary idempotent upsert. |
| Query for a Resource this service has no edges for yet | Returns an empty relationship set, not an error — a brand-new Resource with no relationships yet is a valid, common state. |

## 12. Security

Read-only by construction (Section 5 — no mutating Actions exist), which
meaningfully narrows this service's own attack surface. RBAC still
applies to *queries* — a caller can only traverse to Resources they're
authorized to read (Core Resource Model, Section 7's scope resolution
applies per-node during traversal, not just at the query's starting
Resource).

## 13. Performance

Read-heavy by nature (System Architecture, Section 5) — scales via read
replicas/caching. Eventually-consistent staleness on the order of the
event lane's propagation delay (low-seconds target, System Architecture
Section 5) is an accepted property, not a defect — this was already
decided when D-018 was written and is restated here only because it's
this document's own defining performance characteristic.

## 14. Service Invariants

1. An edge only exists if both the Resources it connects exist (or did
   exist — see #2) — no dangling edges to Resources this service was
   never told about.
2. A `Deleted`/`Archived` event removes or marks stale the edges
   touching that Resource — this service never silently retains edges
   for a Resource that no longer exists.
3. Edge classification (Containment/Reference/Produced-by) is derived
   solely from the event payload and the Core Resource Model's Section
   4 rules — never inferred heuristically.
4. This service never becomes a write path for any Resource, under any
   circumstance, including convenience features proposed later.

## 15. Future Extensions

Relationship-as-first-class-object (Section 9) — revisit if AI/audit/
impact-analysis needs genuinely require auditing an edge's own history,
not before. Graph-specific query languages or a GraphQL-style traversal
API — plausible, no validated need yet.

---
