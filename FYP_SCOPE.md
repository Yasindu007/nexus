# NEXUS — FYP Build Scope

> Not architecture. This is the personal build plan for the CS
> Westminster final year project, sequencing what actually gets built
> from the already-complete Foundation/Design/Services documentation.
> Nothing here supersedes or contradicts those documents — it scopes
> and sequences them against a real timeline and a real workload.

---

## Context this scope is built around

- Timeline: ~18–24 months, calendar time is genuinely available.
- A real production workload will run on NEXUS: an existing e-commerce
  (Shopify-clone) project, with real orders and real customers.
- WSO2 products are a deliberate technology choice (D-017's default),
  reinforced by direct SRE-internship experience with them — a genuine
  strength, not just a default.
- The real workload changes the calculus on Marketplace and Incident
  Engine specifically: both were originally flagged as low
  effort-to-value for a synthetic thesis demo, but a real production
  site generates real incidents over real calendar time, which is
  exactly the kind of evidence a synthetic demo can't produce. Building
  them is justified given this workload — revised from earlier guidance
  that assumed no real production traffic.

## In scope for the build

1. **Platform core** — Resource envelope, Control Plane (Action API,
   Policy Engine, Operation Tracker, Audit Log), Resource Manager,
   Resource Graph. Fully specified, no open design questions.
2. **Configuration & Secrets**, with **WSO2 Identity Server** as the
   Identity Provider (D-017) — the strongest differentiation point,
   given real domain expertise here.
3. **Deployment Engine** + one Kubernetes Deployment Provider.
4. **Observability** — a correlation layer over Prometheus/Grafana/
   OpenSearch, not a reimplementation of them (consistent with the
   platform's original framing). Dashboards and log queries are wired
   through, the same way Azure Workbooks queries Log Analytics.
5. **AI Platform** — grounded diagnosis ("never guess"), which doubles
   as the dissertation's measurable evaluation artifact.
6. **Incident Engine** — justified by the real workload (see Context).
   Correlates real production failures, not synthetic ones. **Also
   NEXUS's first-party ticketing system** — comments, priority, and
   manual ticket creation (not just auto-correlation) make this a
   complete, free, open-source ITSM experience on its own, directly
   supporting the "industry-ready, all-in-one, in-house" pitch. See
   `INCIDENT_ENGINE.md`, Section 10.
7. **Marketplace** — justified by the real workload. The e-commerce
   stack's own dependencies (database, cache, Configuration Packs) are
   a genuine first real Marketplace Item, exercising the saga/
   compensating-action pattern with real stakes rather than a toy
   example.
8. **Notification Provider** wired to wherever alerts should actually
   go (Slack/email/whatever's already in use) — cheap, high real value.
9. **Infrastructure Provisioning** (D-022) — provisioning k3s clusters
   or VMs directly, rather than only deploying onto a manually-bootstrapped
   cluster. Realistically scope this to *one* provisioning target for
   the FYP (e.g. Proxmox, if that's what the old machines run under, or
   a bare-metal-plus-k3s bootstrap script) — the Provider pattern means
   adding a second target later doesn't require redesigning anything.
10. **Alert Rules** (Observability) + `AlertTriggered` → Incident Engine
    — genuinely cheap now that Incident Engine already exists, and
    strengthens the production dogfooding evaluation story (Section
    below): real alerts firing on the real e-commerce workload, not
    just AI-diagnosed after-the-fact failures.

## Named but NOT scoped by this document — needs its own scoping conversation

**The visual front door — Dashboard, Alerts view, Grafana embed/link,
Log viewer.** All four are the same category of missing work: frontend
design and implementation, not backend architecture, and none of them
are designed by anything in `docs/`. Every architecture document treats
"Dashboard" as one of the equal Interfaces (D-002, Interface Parity),
and Alert Rules now exist as a real backend Resource (Observability,
Section 4) — but neither implies a frontend exists. Don't assume any of
this is "already covered" just because the backend concepts and event
plumbing (`AlertTriggered`, the direct-notification path, Section 10a)
are specified. Scope this as one deliberate conversation, not four
separate afterthoughts discovered piecemeal — likely landing on a
minimal admin UI hitting the existing API surface for the FYP, not a
polished product, but that's a decision to make explicitly, not by
default.

## Explicitly deferred (named, not built)

- **Concrete *external* ITSM Provider implementations** (ServiceNow,
  Jira, PagerDuty connectors specifically). NEXUS's own first-party
  ticketing (item 6 above) is the actual deliverable and needs no
  external system to be complete — the Capability Provider abstraction
  for *syncing to* an external tool stays available
  (`INCIDENT_ENGINE.md`, Section 10) at no cost, but building an actual
  ServiceNow/Jira connector has no real audience for a solo operator.
- Full multi-tenant SaaS surface (billing, self-serve signup, external
  paying customers) — already deferred platform-wide by D-014.
- Dedicated-cluster placement tier, Interactive Access Provider,
  Workflow Engine, UI plugin SDK — already named-not-built elsewhere
  in this repository; no new reason to build them now.

## Dogfooding risk — go in with eyes open

Running a real store (real orders, real customer data) on a thesis
project genuinely puts two goals in tension: proving the architecture
is correct, and not losing someone's order. Not a reason to avoid this
— it's a legitimately strong evaluation strategy — but it should be
sequenced deliberately:

- Don't migrate the real store onto NEXUS as the very first workload it
  ever runs. Get the Vertical Slice solid against a throwaway workload
  first.
- Keep backups of anything real (orders, customer data) outside NEXUS's
  own reconciliation loop during the early period — "test drift
  detection" and "protect real business data" should not depend on the
  same untested code path at the same time.
- Manual intervention (`kubectl`, direct DB access) on the real store
  early on is expected, not a failure — Expert-Managed mode (D-011)
  exists in the architecture specifically for this situation.

## Dissertation evaluation story

- **Quantitative:** measure the AI diagnosis's grounded-answer vs.
  honest-"insufficient information" rate against a naive baseline
  chatbot given the same context — a real, defensible metric most FYPs
  in this space don't have.
- **Qualitative:** a real incident log from the production e-commerce
  workload, correlated and diagnosed by Incident Engine + AI Platform,
  over the deployment period. Stronger evidence than fault injection
  alone. Still worth deliberately injecting a few faults (e.g. killing
  a pod to test drift detection) for cases real usage won't naturally
  trigger often enough to observe.

---
