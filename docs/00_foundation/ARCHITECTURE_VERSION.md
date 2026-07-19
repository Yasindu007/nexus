# NEXUS — Architecture Version

**Version:** 1.0
**Status:** Foundation Frozen
**Last review:** After completion of the Glossary (18 terms) and D-020.

---

## What's frozen

- `ARCHITECTURAL_PRINCIPLES.md`
- `DECISION_LOG.md` (D-001 – D-020)
- `GLOSSARY.md`
- `ARCHITECTURE_KNOWLEDGE_BASE.md`

This is a **Foundation Freeze**, not a full Architecture Freeze. It means
these four documents are stable enough for design work to build on them
with confidence — not that NEXUS's architecture is finished.

## What's NOT frozen (the Design layer — expected to evolve)

Core Resource Model, Vertical Slice Milestone, Platform Blueprint, DDD,
System Architecture, Control Plane Specification — and still to come:
API Standards.

**The repository has settled into five tiers, not two:**

1. **Foundation** (frozen) — Principles, Decision Log, Glossary, AKB.
2. **Design** — architecture and domain modeling; no named
   technologies. Core Resource Model, Vertical Slice, Platform
   Blueprint, DDD, System Architecture, Control Plane Specification, API
   Standards.
3. **Services** — ✅ Soft-frozen core (8 documents), plus
   **Infrastructure Provisioning** added post-hoc (D-022) — the
   soft-freeze explicitly allows genuine-gap-driven additions, and this
   qualifies: it closes OQ-016, not a speculative extension. All eight
   original documents complete: Resource Manager, Configuration &
   Secrets, Deployment Provider Contract, Deployment Engine, Resource
   Graph, Observability, AI Platform, Incident Engine, Marketplace.
   "Soft" — unlike the Foundation, a genuine implementation-discovered
   gap can still amend these directly; it just shouldn't be revisited
   for speculative reasons. Notification Service and Capability Registry
   remain Blueprint-level contracts only (Platform Blueprint, Section 2)
   — deliberately not given their own documents, per the write-short
   discipline; they were simple enough not to need one.

   **Pivot, agreed:** further Services-tier expansion (a dedicated
   Notification Service doc, Scheduler, Cache Service, Build Service,
   etc.) is deliberately paused here. The next work is **implementation
   of the platform-infrastructure core**, in this order, to complete the
   Vertical Slice end-to-end and let real implementation feedback — not
   further documentation — surface what's still wrong:
   1. Resource envelope & persistence
   2. Control Plane (Action API, Policy Engine, Operation Tracker,
      Audit Log)
   3. Action registry/catalog — naming note for implementation: if this
      grows into a real subsystem beyond `ListActions`/`DescribeAction`,
      consider "Action Catalog" or "Action Metadata Store" over plain
      "Registry" in code, since its role is discovery and metadata
      lookup, not just registration. Cosmetic, not architectural.
   4. Event bus
   5. Resource Manager
   6. Resource Graph
   7. Configuration & Secrets
   8. Deployment Engine
   9. One Kubernetes Deployment Provider
   10. The Vertical Slice, end-to-end

   Technology-tier documents (concrete product choices — PostgreSQL vs.
   an alternative, NATS vs. Kafka, Vault vs. an alternative) are
   deliberately deferred until *after* this implementation pass, so
   those choices are grounded in a running platform rather than made
   theoretically.
4. **Technology** (not started) — `TECHNOLOGY_DECISIONS.md` (an
   ADR-style log specifically for technology choices, separate from
   architecture decisions), Infrastructure, Deployment, Networking,
   Storage, Security. Where System Architecture's capability contracts
   (Section 7) get matched to actual products.
5. **Implementation** (not started) — API schemas, database schemas,
   Helm charts, Terraform, CI/CD, runbooks.

Each tier depends only on the ones above it. A Technology-tier document
should never need to revisit a Design-tier decision to justify a product
choice — if it does, that's a sign the capability contract in System
Architecture was underspecified, not a reason to skip the contract.

## What "frozen" actually means in practice

- The Foundation may still **grow** — new decisions can be added
  (D-021 onward) as Design work surfaces genuine gaps.
- Existing entries are never edited in place. A decision that needs to
  change is **superseded** by a new, explicitly cross-referenced
  decision (the pattern D-009 → D-011 and D-007 → D-020 already used).
- Any Design document that finds itself needing to contradict a
  Principle, Decision, or Glossary term must stop and propose an ADR +
  version bump instead of quietly working around it.
- Run `ARCHITECTURE_REVIEW_CHECKLIST.md` before accepting anything new
  into either layer.

---