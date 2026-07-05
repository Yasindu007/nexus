# NEXUS — Architectural Principles

> These are timeless. The Decision Log records *specific* decisions and
> their reasoning; this file records the *philosophy* those decisions are
> expressions of. If a future decision seems to violate one of these,
> that's a signal to stop and write an ADR, not to quietly proceed.

---

**Application First**
The Application is the primary unit of management. Infrastructure exists
to realize an Application's desired state, not the other way around.
*(D-005, D-009)*

**Interface Parity — Dashboard and AI are equals**
Every capability exists as an API-first Platform Action before any UI or
AI surface consumes it. Neither interface is a wrapper around the other.
*(D-002)*

**Everything is a Resource**
Every first-class object shares one common envelope for identity, tenant
scope, ownership, and audit — so RBAC, auditing, and eventing work
uniformly across the whole object catalog instead of per-type.
*(D-006)*

**Progressive Disclosure**
Simple by default, powerful when needed. Infrastructure detail (raw K8s
access) is available but never required. *(D-001)*

**Platform Owns Configuration**
Applications consume configuration and secrets by reference; they never
own or manage them directly. *(D-007)*

**Reconciliation Over Assumption**
The platform never assumes its model matches reality. Drift is detected,
surfaced, and reconciled — never silently ignored. *(D-001, D-009)*

**Event-Driven State, Synchronous Commands**
Commands go in through a synchronous Action API; state changes flow out
as events for anything that needs to react. *(D-008)*

**Multi-Tenant by Construction**
Tenant scoping is part of the data model and auth model from the first
schema, not retrofitted. *(D-003, D-004)*

**Cloud Agnostic**
Deployment targets (shared cluster, dedicated cluster, future non-K8s
providers) are pluggable implementations of common interfaces, not
hardcoded paths. *(D-004)*

**Security by Default**
Least-privilege and auditability are defaults, not opt-ins. AI
operational authority is resolved through the same policy and RBAC
engine as every other caller — never a separate, looser standard.
*(D-012)*

**Capability, Not Category**
Extensibility is organized around a Capability Registry that any
Provider (storage, compute, notifications, DNS, AI tools, marketplace
items) registers into — one discovery surface for the Dashboard, AI, and
Marketplace, instead of type-specific extension mechanisms. *(D-013)*

**Supported ≠ Authoritative**
Accepting a deployment source (e.g. raw Kubernetes YAML) does not mean
NEXUS treats it as part of its authoritative desired-state model.
Management mode — not deployment source — determines what lifecycle
guarantees a resource gets. *(D-011)*

**Ground Truth Hierarchy (AI)**
When the AI needs facts, it consults, in order: Live Platform State →
Configuration Service → Knowledge Base → Documentation → RAG → Model
Reasoning. Model reasoning is never treated as authoritative for a
platform fact it could instead look up. Never guess. *(informs OQ-014,
full design belongs in the AI Platform Design document)*

**Observable by Default**
Every managed resource emits enough metrics, logs, events, and audit
information to be diagnosable without additional configuration. This
isn't opt-in instrumentation — it's part of what "managed" means.
*(supports D-009, D-018)*

**Composition over Special Cases**
Prefer composing existing Resources, Capabilities, and Platform Actions
over introducing bespoke object types or one-off workflows. This is what
keeps the object catalog from becoming a pile of exceptions over time.
*(D-006, D-010, D-013, D-019)*

**Stable Internal Identity**
Resources are identified by immutable, platform-generated internal IDs.
External identifiers — GitHub repo names, Kubernetes object names, cloud
resource IDs, email addresses — are *references*, not identities.
Internal relationships never depend on a mutable external name. Renaming
an Organization or Application must never break anything that points to
it. *(D-006)*

---
