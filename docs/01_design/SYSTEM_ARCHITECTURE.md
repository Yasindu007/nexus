# NEXUS — System Architecture

**Layer:** Design (not frozen — builds on Foundation v1.0, Core Resource
Model, Vertical Slice, Platform Blueprint, and DDD)

> Where the Blueprint answered "who owns what" and DDD answered "what
> are the consistency boundaries," this document answers: how does the
> platform actually run? Infrastructure is described as **capability
> contracts** (required properties, not products) — final technology
> selection is deliberately deferred to a future `TECHNOLOGY_DECISIONS.md`
> (an ADR-style log specifically for technology choices, kept separate
> from architecture decisions). If you can mentally simulate "deploy an
> application" or "diagnose a failed deployment" after reading this,
> it's done its job.

---

## 1. Request flow: "Deploy Application," start to finish

Walking the Vertical Slice's Step 4 through the Blueprint's Runtime
Layering (Section 0):

```
1. Interface (CLI/Dashboard/AI) sends DeployApplication command
2. Action API resolves caller identity + RBAC/AI policy (D-012, D-019)
3. Action API dispatches to Workloads context (owns Application aggregate)
4. Workloads validates spec, persists Application (status.phase=pending),
   commits transaction — this is the single-aggregate transaction
   boundary from DDD Section 6
5. Workloads publishes ApplicationCreated (Integration Event, DDD Sec 7)
6. Configuration & Secrets context consumes it, resolves referenced
   Configuration Pack/Secrets, becomes ready to serve them
7. Deployment Engine (domain service within Workloads, DDD Sec 3.3)
   picks up the pending Application, resolves Placement Policy (D-015)
   to a Deployment Provider, requests resolved config
8. Deployment Provider actuates against Infrastructure (creates the
   underlying workload)
9. Deployment Engine updates Application status (phase=active,
   conditions=[Ready], driftStatus=in-sync) — another single-aggregate
   transaction
10. Workloads publishes ApplicationUpdated + DeploymentSucceeded
11. Resource Graph Service consumes both, updates edges
12. Observability begins correlating telemetry against this Application
```

Every arrow here is either a synchronous command (steps 1–4, 7–9) or an
asynchronous event (steps 5–6, 10–12) — no exceptions, per the
Blueprint's communication rules. Nothing here required inventing a new
mechanism; it's the existing contracts, sequenced.

---

## 2. Communication topology

Three lanes, matching the Blueprint's Service Communication Rules,
made concrete:

- **Command lane (synchronous):** Interface → Action API → owning
  context. Request/response; caller blocks for accept/reject.
- **Event lane (asynchronous):** owning context → **Durable Event Bus**
  (capability contract, Section 7.1) → subscribing contexts. At-least-
  once delivery, ordered per aggregate.
- **Query lane (read-only):** client → owning context's store, or →
  Resource Graph Service for relationship queries. Never touches the
  command or event lane.

**Idempotency requirement:** every Platform Action must be safe to
retry with the same idempotency key (derived from `actionId`, Core
Resource Model) without double-applying its effect — required because
the event lane's at-least-once delivery guarantee means consumers *will*
occasionally see the same event twice.

---

## 3. Persistence boundaries — where state lives, who owns it

**Principle: one logical datastore per bounded context.** No context
reads another's tables directly — only through the query lane's public
read surface, or by consuming events. This isn't a technology choice;
it's what makes DDD's context boundaries (Section 3 of `DDD.md`) real
rather than aspirational — a shared database between two contexts is a
transactional coupling in disguise.

| Bounded context | Aggregates stored | Storage contract used |
|---|---|---|
| Tenancy | Organization, Team, Project, Environment, Role/RoleAssignment | Relational OLTP Database (7.2) |
| Identity | Identity Provider config, User | Relational OLTP Database (7.2) |
| Workloads | Application, Database | Relational OLTP Database (7.2) |
| Configuration & Secrets | Configuration Pack, Configuration Profile | Relational OLTP Database (7.2) |
| Configuration & Secrets | Secret, Certificate | Secret Backend Provider (7.4) — deliberately *not* the same store as the rest of the context, since these need encryption-at-rest and rotation semantics the relational store doesn't provide |
| Marketplace | Marketplace Item, Installation | Relational OLTP Database (7.2) |
| Incidents | Incident | Relational OLTP Database (7.2) |
| AI | AI Agent | Relational OLTP Database (7.2) |
| *(generic infra)* Resource Graph | Edges only (DDD Section 5) | Graph Query Store (7.3) |
| *(generic infra)* Observability | Logs, metrics, traces | Log/Metrics/Trace Backend (7.6) |
| *(generic infra)* Action API | Audit records | Relational OLTP Database (7.2), append-only table/pattern |
| *(generic infra)* Deployment Engine | Build artifacts | Object Storage (7.5); container images specifically → OCI Registry (7.7) |

Every context *could* use the same physical database engine — that's a
Technology Decision, not an architecture one — but each gets its own
logical schema/namespace with no cross-schema joins, enforced at the
access-layer, not just by convention.

---

## 4. Reconciliation, end-to-end

The Resource Manager's reconciliation loop (D-009, D-001) is a
continuous **controller pattern**: watch `spec`, compare against
`status`, act on the diff, repeat — never a one-shot imperative script.

```
loop (per Application/Database instance, or triggered by a spec change):
  observed = query current infrastructure state via Deployment Provider
  desired  = read spec
  if observed matches desired:
    status.driftStatus = in-sync
  else:
    attempt to actuate toward desired (create/update infra)
    on success: status reflects new observed state
    on failure: status.conditions includes a Reconciling/Failed
                condition (Core Resource Model, Section 5.1); retry
                with backoff
  periodically (independent of spec changes): re-observe and compare —
  this is what catches drift from changes made outside NEXUS (D-001)
```

**Why this shape matters for failure recovery (Section 6):** because
reconciliation is idempotent and continuous rather than a one-shot
script, a crashed reconciliation worker requires no special recovery
logic — restarting it just means it resumes comparing `spec` to
`status` from persisted state. This is the same property Kubernetes'
own controllers rely on, applied to NEXUS's own Resource envelope
instead of raw K8s objects.

---

## 5. Horizontal scaling

- **Command-lane services** (Action API, per-context command handlers,
  AI Platform) are stateless and scale by replica count behind a load
  balancer — nothing here holds session state.
- **Reconciliation workers** shard by `resourceId` (or `organizationId`,
  for coarser-grained sharding) so multiple Application/Database
  reconciliation loops run in parallel without contention on unrelated
  Resources.
- **Event Bus partitioning** is per-aggregate-ID, preserving ordering
  guarantees for events about the same Application while allowing
  full parallelism across different Applications.
- **Resource Graph queries** scale via read replicas/caching — it's a
  read-heavy, eventually-consistent projection (DDD Section 4), so
  staleness on the order of the event lane's propagation delay is
  acceptable by design, not a bug to eliminate.

**Consistency model, stated plainly:** strong consistency within a
single aggregate's own transaction; eventual consistency everywhere a
transaction boundary is crossed (DDD Section 6). Propagation delay
target: low-seconds, not minutes — a target, not a committed SLO, which
belongs in a future Observability/SRE document once it can be measured
against something real.

---

## 6. Failure recovery

| Failure | Recovery behavior |
|---|---|
| Command rejected/fails | Synchronous failure returned immediately to caller (human or AI) — no partial state, since it's a single-aggregate transaction (DDD Section 6). |
| Event delivery failure | Durable Event Bus contract (7.1) requires at-least-once delivery + dead-letter queue + replay — a crashed subscriber doesn't lose events permanently. |
| Reconciliation worker crash | Self-healing by construction (Section 4) — restart and resume comparing `spec` to `status`. No bespoke crash-recovery logic needed. |
| Marketplace saga step fails | Compensating action, not rollback (DDD Section 3.5) — Installation moves to `partially-failed`; Resources already created in other contexts stay, since their own transactions already committed correctly. |
| Deployment Provider unreachable | Retried with backoff; Application `status.conditions` reflects `Reconciling` or `driftStatus: unknown` rather than silently reporting success. |
| Need to reconstruct "what happened" | Action API's audit log (append-only, Section 3) is the durable source of truth for every command ever issued — usable for postmortem reconstruction even if a context's own store is degraded. |

---

## 7. Infrastructure capability contracts

Each contract states *what's required*, not *what to use*. Candidate
technology families are listed as non-binding examples of what tends to
satisfy a contract like this — final selection is deferred to
`TECHNOLOGY_DECISIONS.md` (a future document, not created yet).

### 7.1 Durable Event Bus
**Responsibilities:** carry Integration Events (DDD Section 7) between
bounded contexts.
**Required properties:** at-least-once delivery; ordered delivery per
aggregate; consumer groups (independent subscribers don't compete for
the same message); replay from a given point; partitioning; dead-letter
queue for poison messages.
**Candidate families (non-binding):** Kafka-like log-based brokers,
NATS JetStream-like lightweight brokers, RabbitMQ-like traditional
message queues.
**Decision:** deferred.

### 7.2 Relational OLTP Database
**Responsibilities:** transactional storage for aggregate `metadata`/
`spec`/`status` (Core Resource Model, Section 2) within a bounded
context.
**Required properties:** ACID transactions scoped to a single aggregate;
optimistic concurrency support (for `resourceVersion`); reasonable
horizontal read scaling (replicas).
**Candidate families:** PostgreSQL-like relational databases.
**Decision:** deferred.

### 7.3 Graph Query Store
**Responsibilities:** serve Resource Graph relationship queries (D-018)
— traversal, impact analysis.
**Required properties:** efficient multi-hop traversal; acceptable
eventual-consistency lag from the event lane; doesn't need ACID
transactions of its own (Section 5 — it's a derived read model, never a
source of truth).
**Candidate families:** dedicated graph databases, or relational
recursive-query approaches over the same OLTP family as 7.2.
**Decision:** deferred (Core Resource Model, Section 9, already flagged
this as open).

### 7.4 Secret Backend Provider
**Responsibilities:** store Secret/Certificate material (D-020) with
encryption at rest, versioning, rotation, and audit — this is also
literally a pluggable Provider per D-004/D-013's pattern, not just an
infra contract.
**Required properties:** encryption at rest; secret versioning;
rotation without downtime; every access audited.
**Candidate families:** dedicated secrets managers, or the platform's
own Deployment Provider's native secret mechanism as a baseline
implementation.
**Decision:** deferred.

### 7.5 Object Storage
**Responsibilities:** store build artifacts and other unstructured
blobs.
**Required properties:** content-addressable or versioned storage;
horizontal scalability; standard object-storage API shape.
**Candidate families:** S3-compatible object stores.
**Decision:** deferred.

### 7.6 OCI Registry
**Responsibilities:** store and serve container images produced by the
Deployment Engine's build path.
**Required properties:** OCI-compliant push/pull; image scanning hook
points (future Security document concern); retention policy support.
**Candidate families:** any OCI-compliant registry.
**Decision:** deferred.

### 7.7 Log/Metrics/Trace Backend
**Responsibilities:** back the Observability context's `GetLogs`/
`GetMetrics`/`GetEvents` queries (Blueprint Section 2).
**Required properties:** structured log ingestion; metrics with
reasonable cardinality limits; trace correlation across the request flow
in Section 1.
**Candidate families:** Prometheus-like metrics stores, OpenSearch-like
log search backends, any OTel-compatible tracing backend.
**Decision:** deferred — this one was already named directionally
(Prometheus/Grafana/OpenSearch) as far back as the original PRD framing,
but is still treated as deferred here for consistency; confirming it
belongs in `TECHNOLOGY_DECISIONS.md`, not silently assumed.

### 7.8 Distributed Cache *(optional — not required for v0.1)*
**Responsibilities:** reduce read load on 7.2/7.3 for hot paths.
**Required properties:** TTL support; acceptable staleness bounds.
**Candidate families (non-binding):** Redis-like in-memory stores.
**Decision:** deferred, and explicitly out of scope for the Vertical
Slice (Section 4 of that document already cut performance optimization
concerns for v0.1).

---

## 8. Runtime invariants

Things that must always be true, regardless of which service, which
Resource kind, or which caller is involved — these are runtime laws, not
guidelines, and every subsystem design document from here on is
implicitly bound by them:

1. Every command passes through the Platform Control Plane
   (`CONTROL_PLANE_SPEC.md`). No exceptions, no direct writes.
2. Every Resource has exactly one owning bounded context (DDD, Section
   3). Only the owner mutates it. No service reaches into another
   context's datastore directly (Section 3) — every cross-context read
   goes through a published query surface or an event.
3. Every state-changing mutation emits at least one event — at minimum
   the automatic lifecycle event for its kind (Core Resource Model,
   Section 5.2).
4. Every Platform Action invocation produces exactly one audit record
   (D-019) — success, failure, or rejection alike; never zero, never
   more than one per invocation.
5. Every Resource has exactly one canonical, immutable, platform-
   generated ID (Stable Internal Identity principle) — never derived
   from a mutable external name.
6. AI never bypasses the Policy Engine (D-012) — an AI Agent is just
   another caller identity to the Control Plane, not a privileged path.
7. Secret material (Secret, Certificate) never leaves the Configuration
   & Secrets Service in raw form — not in an API response, not in an
   event payload, not in a log line.
8. A transaction never spans more than one aggregate instance (DDD,
   Section 6) — cross-context consistency is always eventual, via events
   or sagas, never a distributed transaction.
9. Every Resource mutation is idempotent under its `resourceVersion`
   (Core Resource Model, Section 2.1) — safely retriable with the same
   effect, which is what makes the Control Plane's at-least-once event
   delivery (Section 7.1) safe rather than dangerous.

If a future design document's proposed behavior would violate one of
these, that's the same signal as violating a Principle (Architecture
Review Checklist) — stop, and either find a design that doesn't, or
propose why the invariant itself needs to change (which is a Foundation
change, and a large one).

---

## 9. What this document deliberately does not do

- Does not name a single product — that's `TECHNOLOGY_DECISIONS.md`'s
  job, once written.
- Does not restate service ownership (Blueprint) or aggregate/context
  boundaries (DDD) — it assumes both and builds runtime behavior on top.
- Does not define API request/response schemas — that's the API
  Standards document.
- Does not set committed performance SLOs — Section 5's propagation
  target is a design goal, not a promise; real SLOs belong in a future
  SRE/Observability document once there's something running to measure.

---
