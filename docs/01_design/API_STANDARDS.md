# NEXUS — API Standards

**Layer:** Design (not frozen — builds on Foundation v1.0, Core Resource
Model, DDD, System Architecture, Control Plane Specification)

> Scope, deliberately narrow: given everything already decided, what
> does every API NEXUS exposes actually look like on the wire? Action
> lifecycle, reconciliation, eventing, saga behavior, bounded contexts,
> and deployment flow are owned by earlier documents and are not
> revisited here — only applied.

---

## 0. API philosophy

- **Resource-oriented by default.** URLs name Resources (Core Resource
  Model); they don't name procedures.
- **State changes happen through Platform Actions, not arbitrary PATCH
  semantics.** There is no generic "update this field" endpoint — every
  mutation is a named, discoverable Action (Control Plane Spec, Section
  2), even a simple rename.
- **Long-running work returns an Operation.** A client is never left
  blocking indefinitely (D-021).
- **Queries never have side effects.** A GET is always safe to retry,
  cache, or issue speculatively.
- **Every interface — Dashboard, CLI, AI, SDK — consumes this same
  surface.** There is no private or higher-privilege API for any one of
  them (D-002).

---

## 1. URI conventions

**Resources** are addressed hierarchically, following the Tenancy
containment chain (DDD, Section 3.1):

```
/organizations/{organizationId}
/organizations/{organizationId}/projects/{projectId}
/organizations/{organizationId}/projects/{projectId}/environments/{environmentId}
/organizations/{organizationId}/projects/{projectId}/environments/{environmentId}/applications/{applicationId}
```

Resources with reference (not containment) relationships are addressed
at their own top-level path and referenced by ID, never nested under
something they don't belong to (Core Resource Model, Section 4):
`/organizations/{organizationId}/secrets/{secretId}`,
`/organizations/{organizationId}/config-packs/{configPackId}`.

**No generic PUT/PATCH/DELETE on any Resource.** This is the direct
consequence of the Philosophy section, not a separate style choice.
Reads are `GET`. Every mutation — including deletion — is a `POST` to a
named action sub-path:

```
POST /applications/{applicationId}/actions/deploy
POST /applications/{applicationId}/actions/scale
POST /applications/{applicationId}/actions/archive
```

Creation actions may use a plain collection `POST` where that reads more
naturally (`POST /organizations/{organizationId}/projects` to create a
Project) — this is routing sugar over the same underlying Platform
Action (`CreateProject`), not a different mechanism. The URL shape never
implies different guarantees than the `/actions/{actionType}` form.

**Control-plane-level endpoints** (not scoped to one Resource instance):
```
GET  /actions                     → ListActions (Control Plane Spec 2.2)
GET  /actions/{actionType}        → DescribeAction
GET  /operations/{operationId}    → poll an Operation
POST /operations/{operationId}/actions/cancel → CancelOperation
```

---

## 2. Request/response envelope

**Single resource:**
```json
{ "data": { ... }, "meta": { "requestId": "...", "timestamp": "..." } }
```

**Collection:**
```json
{ "data": [ ... ], "meta": { "pagination": { "nextPageToken": "..." } } }
```

**Long-running action response (`202 Accepted`):**
```json
{
  "data": { "operationId": "...", "phase": "Pending", "pollUrl": "/operations/..." },
  "meta": { "requestId": "..." }
}
```

**Synchronous action response (`200 OK`):** the result, in the same
single-resource envelope shape.

---

## 3. Error model

```json
{
  "error": {
    "code": "RESOURCE_VERSION_CONFLICT",
    "message": "human-readable explanation",
    "correlationId": "<the actionId this request produced>",
    "details": [ { "field": "...", "issue": "..." } ]
  }
}
```

`correlationId` is always the `actionId` the Control Plane assigned to
this invocation (Control Plane Spec, Section 6) — a client reporting an
error hands back exactly the identifier that ties to its audit record,
with nothing to look up in between.

| HTTP status | `code` | When |
|---|---|---|
| 400 | `INVALID_INPUT` | Request fails the Action's declared input schema (Control Plane Spec 2.1) |
| 403 | `POLICY_DENIED` | Policy Engine rejected the invocation (D-012) |
| 404 | `RESOURCE_NOT_FOUND` / `ACTION_NOT_FOUND` | Target Resource or `actionType` doesn't exist |
| 409 | `RESOURCE_VERSION_CONFLICT` | Optimistic concurrency check failed (Section 4) |
| 422 | `ACTION_NOT_CANCELLABLE` | `CancelOperation` invoked against an Operation whose Action Definition declares `isCancellable: false` (Control Plane Spec, Section 4) |

---

## 4. Optimistic concurrency

Every Resource read includes its current `resourceVersion` (Core
Resource Model, Section 2.1). A mutating Action that targets an existing
Resource must supply the `resourceVersion` it last read, via an
`If-Match` header. A mismatch returns `409 RESOURCE_VERSION_CONFLICT` —
the client re-reads and retries, rather than the platform silently
picking a winner between two concurrent writers.

---

## 5. Idempotency keys

Every Action invocation accepts an optional client-supplied
`Idempotency-Key` header. If a request with the same key is received
again within the retention window, the platform returns the original
response rather than re-executing — this is what makes network-level
retries safe without double-applying an effect, and is the client-facing
half of runtime invariant #9 (System Architecture, Section 8): every
Resource mutation is idempotent. If a client omits the header, the
platform is not obligated to deduplicate — this is an opt-in safety net,
not a substitute for a client handling its own retry logic sensibly.

---

## 6. Pagination, filtering, sorting

- **Cursor-based pagination** (`pageToken`/`nextPageToken`), not
  offset-based — Resource collections are live and change under
  concurrent writes, which makes offset pagination silently skip or
  duplicate items.
- **Filtering** (`?filter=`) is supported on `labels` (Core Resource
  Model, Section 2.1) and other indexed metadata fields. Filtering on
  arbitrary `spec` fields or relationship traversal is explicitly a
  Resource Graph Service query (Blueprint, Section 2), not a basic
  collection-list capability — asking a Resource's own collection
  endpoint to do graph-shaped queries is a category error this API
  deliberately doesn't support.
- **Sorting** (`?sort=`) supported on `createdAt`, `updatedAt`, and
  `name` by default; kind-specific sortable fields are declared per
  endpoint, not universal.

---

## 7. Field projection

`?fields=` sparse fieldset support is useful but optional, and
explicitly deferred past v0.1 — nothing in the Vertical Slice requires
it, and it adds real complexity (partial-response caching, schema
validation of a dynamic response shape) for a convenience feature.
Revisit once a real client-performance need appears.

---

## 8. API versioning and content negotiation

- **Coarse API-surface versioning** via URL prefix: `/v1/...`. A breaking
  change to the envelope, error model, or URI conventions themselves
  would justify a `/v2`.
- **Fine-grained Action versioning** is independent of the URL version
  and already fully specified (Control Plane Spec, Section 5) —
  `DeployApplication.v2` can exist under `/v1` without forcing a
  surface-wide version bump. These two versioning axes are deliberately
  decoupled.
- **Content negotiation:** `application/json` is the default and only
  required format. The `Accept` header mechanism exists to allow a
  future format (e.g. a binary encoding for internal service-to-service
  calls, a Technology-tier concern) without redesigning this document —
  not selecting one now.

---

## 9. Authentication and authorization

`Authorization: Bearer <token>`, issued by the caller's Identity
Provider (D-017). The token resolves to a caller identity the Policy
Engine evaluates identically regardless of what issued the call
(Interface Parity, D-002) — an AI Agent presents a token resolving to
its `aiAgentId` (D-012) through the exact same header, not a separate
mechanism. There is no API-key-vs-AI-vs-user distinction at the
transport layer; the distinction lives entirely in what the Policy
Engine resolves the token to.

---

## 10. Long-running operations on the wire

- An Action endpoint returns `200 OK` with the result if the Action
  Definition declares it non-long-running, or `202 Accepted` with an
  Operation envelope (Section 2) if it's long-running (Control Plane
  Spec, Section 2.1) — the client doesn't have to guess which.
- `GET /operations/{operationId}` polls current status. The response
  uses **Operation's own `phase` vocabulary** (`Pending → Running →
  Succeeded | Failed | Cancelled | TimedOut`) — explicitly not the
  generic Resource `phase` default (Core Resource Model, Section 2.3 and
  3.1), since that's precisely the case that vocabulary was found not to
  fit.
- Clients preferring push over poll may instead subscribe to
  `OperationUpdated` events (Control Plane Spec, Section 4) through
  whatever event-delivery mechanism the Technology tier eventually
  selects — polling always works as a fallback regardless.

---

## 11. Consistency expectations (stated per read, not assumed uniform)

- A `GET` on a Resource's own endpoint (e.g.
  `/applications/{applicationId}`) is **strongly consistent** as of the
  last successful write to that aggregate (DDD, Section 6) — it reads
  from the owning context's own store, not a projection.
- A `GET` through the Resource Graph Service, or any cross-context
  projection, is **eventually consistent** — propagation delay on the
  order of low-seconds (System Architecture, Section 5), not a committed
  SLO. A client must not assume a relationship created one request ago
  is already visible in a Graph query.
- Every endpoint's documentation must state which of these two it is —
  this API deliberately has no single uniform consistency guarantee to
  fall back on, because DDD's context boundaries (Section 6) mean one
  doesn't actually exist.

---

## 12. What this document deliberately does not do

- Does not redefine Action lifecycle, reconciliation, eventing, saga
  behavior, bounded contexts, or deployment flow — all owned by
  `CONTROL_PLANE_SPEC.md`, `SYSTEM_ARCHITECTURE.md`, and `DDD.md`.
  respectively.
- Does not select a message-transport technology for the
  push-notification alternative in Section 10 — Technology tier.
- Does not enumerate every endpoint NEXUS will ever have — each owning
  service's own design document adds its specific Action and Resource
  endpoints on top of these conventions.

---
