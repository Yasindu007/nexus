# NEXUS — Control Plane Specification

**Layer:** Design (not frozen — builds on Foundation v1.0, Core Resource
Model, Platform Blueprint, DDD, System Architecture)

> Every document since the Platform Blueprint has referenced "the Action
> API" without it having a complete specification of its own. This
> closes that gap. It also renames the framing, not the underlying
> decisions: what's been called "Action API & Policy Engine" is properly
> the **Platform Control Plane** — NEXUS's equivalent of Azure Resource
> Manager or the Kubernetes API Server. The Action API is one subsystem
> inside it, not a synonym for the whole thing.

---

## 1. The Platform Control Plane

Four subsystems, all "Control Plane" in the Blueprint's Runtime
Layering (Section 0) — nothing here changes that layering, it names
what was already inside the box:

- **Action API** — receives and routes command invocations.
- **Policy Engine** — resolves RBAC (D-006 Section 7) and AI-execution
  policy (D-012) for every invocation.
- **Operation Tracker** — creates and updates Operations for
  long-running Actions (D-021).
- **Audit Log** — the permanent, append-only record of every invocation
  (D-019).

Every Interface (Dashboard, CLI, AI, REST, and — per the question this
document exists to answer — Marketplace) goes through all four in
sequence for every command. None of the four is optional or bypassable;
that's the entire point of D-019.

---

## 2. What a Platform Action is (formalized)

A Platform Action has two parts, distinguished because they change at
different rates:

- **Definition** (`actionType`, e.g. `DeployApplication`) — registered
  once by the owning service (Blueprint, Section 2): its input schema,
  its risk tier (D-012), whether it can be long-running, and which
  Resource kind(s) it targets. Definitions are versioned (see Section
  5).
- **Invocation** (`actionId`) — one specific call of a Definition, with
  its own audit record and, if long-running, its own Operation.

### 2.1 Registration

A service registers an Action Definition with the Control Plane at
startup (or deployment), declaring: `actionType`, target Resource
kind(s), input schema, risk tier, and `isLongRunning: boolean`. The
Control Plane rejects any invocation of an unregistered `actionType` —
there is no dynamic/ad hoc action invocation path.

### 2.2 Discovery

Registered Action Definitions are queryable (`ListActions`,
`DescribeAction`) — this is what lets the AI Tool Registry (D-013) and
the Dashboard both build their available-actions surface from the same
source, rather than each hardcoding a list, which is a direct
application of Interface Parity (D-002).

**Future candidate, not built now:** as Dashboard, AI, SDK generation,
CLI, documentation, and Marketplace all come to depend on this
discovery surface, a dedicated **Action Registry** as a fifth named
Control Plane subsystem (alongside Action API, Policy Engine, Operation
Tracker, Audit Log) may earn its place — formalizing registration/
discovery as explicit metadata management rather than an implementation
detail of the Action API. Not needed yet; `ListActions`/`DescribeAction`
cover what's required today. Named here so it isn't forgotten, per the
same standard applied to Workflow Engine and the Configuration Service's
speculative future scope.

---

## 3. Invocation paths — all four, identical from the Control Plane's view

Dashboard, CLI, AI, and Marketplace all invoke Actions the same way,
per D-002's Interface Parity — the Control Plane cannot distinguish
"where" a call came from except by the caller identity attached to it
(a User, or an `aiAgentId`, D-012):

```
Caller (Dashboard user | CLI | AI Agent | Marketplace saga step)
  → Action API: validate actionType exists, validate input against schema
  → Policy Engine: resolve (caller × role/AI-policy × target Resource scope)
      → deny → synchronous rejection, audited, done
      → allow → continue
  → owning service: execute
      → completes immediately → Audit Log records result → synchronous response
      → is long-running (per Definition, Section 2.1) → Operation Tracker
        creates an Operation → synchronous response = Operation handle
        → Audit Log records the invocation regardless
```

Marketplace's saga (DDD, Section 3.5) is not a special invocation
path — each step is a completely ordinary Action invocation, which is
exactly what makes the saga pattern work: Marketplace doesn't need
elevated or different access to cause an Application/Database/Secret to
be created, it just calls the same Actions Dashboard/CLI/AI would.

---

## 4. Long-running operations (D-021, made concrete)

```
Operation created (Pending)
  → Running, progress updates (e.g. 25%, 60% — optional per Action, not
    guaranteed granularity for every Action type)
  → Succeeded | Failed | Cancelled | TimedOut
```

- **Polling:** `GetOperation(operationId)` — a Query (read-only, no side
  effects, per the Blueprint's communication rules).
- **Subscription:** Operation status changes are also published as
  events (`OperationUpdated`, extending D-008's convention), so a caller
  can subscribe instead of polling.
- **Cancellation:** `CancelOperation(operationId)` — itself a Platform
  Action, subject to the same Policy Engine check as anything else.
  Not every Operation is cancellable mid-flight (a Definition declares
  `isCancellable`); attempting to cancel a non-cancellable Operation is
  a rejected Action, not a silent no-op.
- **Rollback:** distinct from cancellation — rollback undoes a
  *completed* (usually failed) Operation's effects, and is itself a
  separate Platform Action (e.g. `RollbackDeployment`, already named in
  D-002's original examples), not an automatic Operation Tracker
  behavior. The Operation Tracker tracks progress; it doesn't decide
  when to roll back.

---

## 5. Versioning

An Action Definition's input schema can change over time. Two rules,
kept deliberately simple for now:

- A new, incompatible input shape is a **new `actionType` version**
  (e.g. `DeployApplication.v2`), not a silent mutation of `v1`'s schema
  — existing callers (including any cached AI Tool Registry entries)
  must not break without warning.
- Backward-compatible additions (new optional fields) don't require a
  version bump.

Full deprecation/sunset policy for old Action versions is deferred to a
future governance note once there's a real second version to learn
from — not designed speculatively here.

---

## 6. Audit record linkage

Every invocation's audit record (owned by the Control Plane, System
Architecture Section 3) links: `actionId`, `actionType` + version,
caller identity (`userId` or `aiAgentId`), target `resourceId`(s),
timestamp, Policy Engine decision (allow/deny + which rule matched), and
— if long-running — the `operationId` it produced. This is what makes
"every action is auditable" (D-019) mean something concrete rather than
just "there's a log somewhere."

---

## 7. What this document deliberately does not do

- Does not define the wire format (REST/gRPC/etc.) — that's API
  Standards, next in sequence, which can now build directly on Sections
  2–4 instead of re-deriving them.
- Does not enumerate every Action Definition NEXUS will ever have — the
  Vertical Slice's nine actions (plus this document's `ListActions`,
  `DescribeAction`, `GetOperation`, `CancelOperation`) are the current
  known set; each owning service's design document adds its own.
- Does not pick a technology for the Audit Log or Operation store —
  those are Relational OLTP Database contract instances (System
  Architecture, Section 7.2), per the existing capability-contract
  approach.

---
