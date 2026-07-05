# NEXUS — Open Questions

> Anything that hasn't been decided lives here, not silently assumed
> anywhere else. Move an item to DECISION_LOG.md once it's resolved.
>
> Resolved since last revision: OQ-001 (SaaS scope) → D-014,
> OQ-003 + OQ-004 (tenancy hierarchy) → D-016, OQ-005 (identity) → D-017,
> "Resource Graph" → D-018, event-bus naming convention folded into D-008.

---

### OQ-002 — Dedicated-cluster eligibility rules (business policy, not architecture)
The *mechanism* is decided (D-015 — pluggable placement policies). What
remains open is purely which business rules apply (which plan tiers,
which compliance flags, etc. trigger dedicated-cluster placement). This
does not block architecture and can be resolved whenever Plans/Pricing
are designed.

### OQ-014 — AI knowledge sources
Where does the AI get authoritative information: live platform state,
the Knowledge Base docs, a RAG/embedding layer, or model reasoning as a
last resort? The guiding hierarchy (Live State → Config Service →
Knowledge Base → Documentation → RAG → Model Reasoning → Never Guess) is
now recorded as a principle in ARCHITECTURAL_PRINCIPLES.md, but the full
design belongs in the dedicated AI Platform Design document.

> Resolved since last revision: OQ-016 (Infrastructure Provisioning
> Boundary) → D-022.

### OQ-015 — Deployment Profile & Default Footprint
Should NEXUS define a distinct **Lean** deployment profile
(single-node or a handful of modest machines — old laptops, mini PCs —
homelab-appropriate), alongside the current SaaS-oriented defaults?
Specifically: should the Lean profile use a lightweight default Identity
Provider instead of WSO2 IS (D-017), and should the Durable Event Bus
and Graph Query Store capability contracts (System Architecture,
Sections 7.1/7.3) explicitly permit trivial embedded implementations on
a single node? Or is a small VM cluster with a real broker, identity
server, and graph store treated as a fixed cost of running NEXUS
regardless of deployment size? This directly affects whether NEXUS can
honestly serve the "point a repo at it, get a URL, minimal interaction,
runs on old hardware" use case (closer to a self-hosted Vercel/Netlify)
without contradicting its current enterprise/SaaS-oriented defaults.

---