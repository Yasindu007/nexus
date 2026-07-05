# NEXUS — AI Platform (Service Specification)

**Layer:** Services (sixth document — builds on `RESOURCE_MANAGER.md`,
`RESOURCE_GRAPH.md`, `OBSERVABILITY.md`, `CONTROL_PLANE_SPEC.md`,
`CONFIGURATION_SECRETS_SERVICE.md`)

Follows `SERVICE_SPEC_TEMPLATE.md`. This document is a test as much as a
specification: if it needs a major new architectural primitive to
function, that's a signal something belongs in the Design tier instead
of being improvised here. It doesn't.

---

## 1. Purpose

Provides the AI Agent identity (D-012) and the reasoning/orchestration
layer that invokes Platform Actions exactly like Dashboard or CLI
(D-002), grounded by the Ground Truth Hierarchy principle. Everything it
needs already exists elsewhere: Resource state (Resource Manager),
relationships (Resource Graph), telemetry (Observability), Actions and
policy (Control Plane), configuration without disclosure (Configuration
& Secrets). This document describes reasoning and orchestration, not
infrastructure.

## 2. Responsibilities

- Maintain the AI Agent identity/credential per Organization (D-012).
- Assemble context for a reasoning task by querying — never guessing —
  Resource Graph, Observability, and Resource Manager, per the Ground
  Truth Hierarchy (Live State → Configuration Service → Knowledge Base →
  Documentation → RAG → Model Reasoning → Never Guess).
- Plan a sequence of Platform Action invocations to accomplish a
  requested task, respecting each Action's declared risk tier (D-012)
  and the Operation model (D-021) for anything long-running.
- Invoke Actions through the Control Plane exactly as any other caller
  would (`CONTROL_PLANE_SPEC.md`, Section 3) — no privileged path.
- Surface tool/Action availability by querying the Control Plane's
  `ListActions`/`DescribeAction` (`CONTROL_PLANE_SPEC.md`, Section 2.2)
  rather than maintaining its own hardcoded tool list.

## 3. Non-responsibilities

| Owns | Never owns |
|---|---|
| The AI Agent identity and its policy binding | Any Resource's `spec`/`status` (Resource Manager) |
| Context assembly (querying, not storing) | The Resource Graph's edges, or Observability's telemetry store |
| Planning — sequencing which Actions to invoke | RBAC/policy decisions — the Policy Engine decides allow/deny, AI Platform only proposes (Section 9) |
| Its own reasoning process | Secret/Certificate values — AI Platform queries through the same non-disclosure boundary as everything else (`CONFIGURATION_SECRETS_SERVICE.md`) |

## 4. Owned Resources

`AI Agent` only (Glossary) — deliberately thin, per the DDD finding
(Section 3.7) that this aggregate holds identity and policy defaults,
nothing else. All the state it reasons about belongs to other contexts
and is read via Queries, never duplicated here.

## 5. Owned Platform Actions

None of its own. AI Platform *invokes* other services' Actions under its
`aiAgentId` identity (D-012) — it doesn't define any Actions unique to
itself. (A future `AskAI`/`RequestRecommendation`-style entry point, if
one turns out to be needed as a distinct Action rather than a direct
reasoning-layer invocation, is a Future Extension, Section 15 — not
required by anything specified so far.)

## 6. Published / Consumed Events

**Publishes:** nothing directly — publishing happens via whichever
Action AI Platform invoked (Section 2), same as any other caller.

**Consumes:** nothing required for the Vertical Slice's reactive
diagnosis case (Step 10) — a query-on-demand model. Proactive
recommend-tier behavior (subscribing to events to suggest action before
being asked) is explicitly out of scope here; see Section 15.

## 7. Public Queries

None of its own — it queries *other* services' existing surfaces
(Resource Manager, Resource Graph, Observability). AI Platform adds no
new query surface to the platform; it's a consumer of the ones that
already exist.

## 8. Persistence

None beyond the AI Agent Resource itself (Resource Manager, standard
envelope). No memory, context cache, or conversation store — see
Section 15; nothing in the Vertical Slice requires state to persist
across a single diagnostic query.

## 9. Reconciliation

**N/A.** AI Agent is non-reconcilable (no infrastructure to drift
against) — pure identity plus policy configuration.

## 10. The diagnosis flow, concretely (Vertical Slice Step 10)

Grounding Section 2 in the actual scenario this document has to satisfy:

```
1. "Why is my application failing?" (query, not an Action)
2. AI Platform resolves the target Application via Resource Manager
3. Queries Resource Graph for related Resources (Database, Configuration
   Pack, Secret references — never the Secret's value itself)
4. Queries Observability for status.conditions, recent events, and logs
   for the Application and its related Resources
5. Reasons over what was actually retrieved — never fills a gap with
   plausible-sounding invention (Ground Truth Hierarchy's "Never Guess")
6. If the retrieved conditions/logs don't contain enough information to
   answer, the honest response is "I don't have enough information,"
   not a fabricated diagnosis
```

Nothing here is a new mechanism — it's Sections 2 and the Ground Truth
Hierarchy principle applied to one concrete case, which is exactly what
this document is supposed to demonstrate rather than invent.

## 11. External Dependencies

Control Plane (identity, policy, Action invocation), Resource Manager,
Resource Graph, Observability, Configuration & Secrets Service (for
non-disclosed configuration context, if ever relevant to a diagnosis).

## 12. Failure Modes

| Failure | Behavior |
|---|---|
| Resource Graph or Observability unreachable during context assembly | AI Platform reports it cannot complete the diagnosis with current information — never proceeds to reason over partial context as if it were complete. |
| Policy Engine denies a proposed Action | Rejected exactly like any other caller's denied Action (D-012) — AI Platform has no override, no privileged retry path. |
| An Action AI Platform invoked fails | Reported like any Action failure (Control Plane Spec, Section 6's audit linkage) — not silently retried without the same backoff/idempotency rules every other caller follows. |

## 13. Security

An AI Agent is just another caller identity to the Policy Engine
(runtime invariant #6, System Architecture Section 8) — this document
introduces no new trust boundary and must not be implemented in a way
that creates one (e.g. a "trusted internal service" bypass would violate
that invariant directly, not just be bad practice).

## 14. Performance

Context assembly (Section 10) fans out to multiple services per
diagnostic query — Resource Graph, Observability, Resource Manager.
Latency here is bounded by the slowest of those, not by anything AI
Platform itself does; no independent scaling concern beyond what those
services already define.

## 15. Service Invariants

1. AI Platform never bypasses the Policy Engine — restated here as this
   service's own invariant, not just a platform-wide one, because it's
   the invariant most likely to be violated by a well-intentioned
   performance shortcut.
2. AI Platform never fabricates a fact it could instead retrieve (Ground
   Truth Hierarchy) — an honest "insufficient information" is always
   preferred over a plausible-sounding guess.
3. AI Platform never receives a raw Secret/Certificate value — it
   queries through the same non-disclosure boundary as every other
   caller (`CONFIGURATION_SECRETS_SERVICE.md`).
4. AI Platform owns no query surface, no telemetry store, and no
   Resource envelope beyond `AI Agent` itself — every fact it reasons
   over is fetched fresh from its owning service, never cached as a
   second source of truth.

## 16. Future Extensions

Named, not built, consistent with this repository's established
pattern:
- **Memory/context persistence** across multiple queries or a
  conversation — no validated need yet; the Vertical Slice's diagnosis
  case is single-shot.
- **Proactive (event-subscribed) recommend-tier behavior** — D-012
  already supports this in principle; not exercised by anything
  specified so far.
- **RAG over documentation/Knowledge Base** — the Ground Truth
  Hierarchy names this tier explicitly; no concrete design yet, since
  live state alone satisfies the Vertical Slice.
- **A dedicated `AskAI` Platform Action** if direct reasoning-layer
  invocation turns out to need the same auditability/Operation-tracking
  treatment as everything else — plausible, not required yet since
  every *effect* it causes already goes through an ordinary Action.
- Internal decomposition (gateway, planner, tool executor, context
  builder — flagged as likely back in the Platform Blueprint's AI
  Platform entry) — this document remains the façade over that eventual
  structure, not a redesign of it.

---
