# NEXUS — Service Specification Template

> Every Services-tier document follows this shape. It extends the
> Platform Blueprint's contract fields (Owns/Reads/Publishes/Consumes/
> Dependencies/Vertical Slice steps) rather than replacing them — a
> service spec restates its Blueprint entry briefly, then goes deep.

1. **Purpose** — one paragraph, why this service exists.
2. **Responsibilities** — what it actually does.
3. **Non-responsibilities** — explicit anti-scope, as an **Owns / Never
   Owns** table wherever possible (faster to scan than prose, and harder
   to accidentally violate later). This is the section most templates
   skip and most drift starts from; stating what a generic/foundational
   service does *not* decide is what stops it slowly absorbing business
   logic it shouldn't own.
4. **Owned Resources** — restates Blueprint's "Owns," then goes into
   kind-specific `spec`/`status` detail beyond the base envelope.
5. **Owned Platform Actions** — each with input shape, risk tier
   (D-012), and whether it's long-running (D-021).
6. **Published / Consumed Events** — restates Blueprint's
   Publishes/Consumes.
7. **Public Queries** — the read surface (API Standards, Section 1).
8. **Persistence** — which System Architecture Section 7 capability
   contract backs it, and any nuance.
9. **Reconciliation** — if applicable; explicitly "N/A" if not, rather
   than silently omitted.
10. **External Dependencies** — restates Blueprint's "Dependencies" with
    the operational detail (retries, timeouts) that field didn't need.
11. **Failure Modes** — what breaks, and what happens when it does.
12. **Security** — trust boundary, what this service must never assume.
13. **Performance** — scaling shape (System Architecture, Section 5),
    applied specifically.
14. **Service Invariants** — properties that must always hold for this
    service specifically, the same style as System Architecture's
    platform-wide runtime invariants but scoped to this service's own
    domain. These get mechanically checked during design review.
15. **Future Extensions** — named, not built, per the established
    pattern (Workflow Engine, Action Registry, etc.).

**Write short.** Common mechanics — resource lifecycle, the
reconciliation framework, Action execution, API conventions, event
publishing, persistence contracts — are defined once, in the
foundational and Resource Manager documents. A service spec references
them; it doesn't re-explain them. Sections above should describe what's
*unique* to this service. If a section would just restate something
`RESOURCE_MANAGER.md` or `CONTROL_PLANE_SPEC.md` already says, link to
it instead of repeating it — that's what keeps eight of these documents
from slowly diverging from each other.

---
