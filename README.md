# NEXUS

An AI-native, application-first, cloud-agnostic Internal Developer
Platform. Kubernetes is the current implementation target, not the
architecture — NEXUS is an Application Platform, not a Kubernetes
dashboard (see `docs/00_foundation/DECISION_LOG.md`, D-005).

## Status

- **Foundation:** ✅ Frozen (v1.0)
- **Design:** ✅ Complete
- **Services:** ✅ Complete (soft-frozen)
- **Technology:** ⏳ Not started
- **Implementation:** ⏳ Not started

See `docs/00_foundation/ARCHITECTURE_VERSION.md` for exactly what that
means and what happens next.

## Start here

1. `docs/00_foundation/ARCHITECTURE_KNOWLEDGE_BASE.md` — read this
   first, always. It's the orientation document, not a duplicate of
   everything else.
2. `docs/00_foundation/ARCHITECTURAL_PRINCIPLES.md`,
   `DECISION_LOG.md`, `GLOSSARY.md` — the frozen source of truth
   everything else builds on.
3. `docs/01_design/` — how the platform is shaped: resource model,
   domain boundaries, runtime behavior, control plane, API conventions.
4. `docs/02_services/` — per-subsystem specifications, each following
   `SERVICE_SPEC_TEMPLATE.md`.

## Session bootstrap (for any AI assistant working in this repo)

Before doing anything else, read in order:
1. `docs/00_foundation/ARCHITECTURE_KNOWLEDGE_BASE.md`
2. `docs/00_foundation/DECISION_LOG.md`
3. `docs/00_foundation/GLOSSARY.md`
4. `docs/00_foundation/ARCHITECTURE_REVIEW_CHECKLIST.md`
5. `docs/00_foundation/OPEN_QUESTIONS.md`

Do not make architecture decisions that contradict these documents. If a
past decision should change, don't silently redefine it — explain why,
list alternatives, state the impact, and propose an ADR (a new,
cross-referenced entry in `DECISION_LOG.md`) instead. Treat this
documentation as the single source of truth; you are continuing an
existing project, not starting a new one.

## Governance

- **Foundation is frozen.** Principles, Decision Log, Glossary, and the
  AKB change only via a new, explicitly cross-referenced Decision Log
  entry — never an in-place edit.
- **Design and Services are "soft-frozen."** They can be amended
  directly if implementation exposes a genuine gap — but check
  `docs/00_foundation/ARCHITECTURE_REVIEW_CHECKLIST.md` first, and don't
  revisit them for speculative reasons.
- **`IMPLEMENTATION_NOTES.md`** (repo root) is a scratchpad for
  observations made during implementation — not architecture. Review it
  periodically; only genuine architectural gaps found there should ever
  result in a documentation change.

## Repository layout

```
nexus/
├── README.md                    ← you are here
├── IMPLEMENTATION_NOTES.md       ← scratchpad, not architecture
├── docs/
│   ├── 00_foundation/            ← frozen (v1.0)
│   ├── 01_design/                ← complete
│   ├── 02_services/              ← complete (soft-frozen)
│   ├── 03_technology/            ← not started
│   └── 04_implementation/        ← not started
└── services/                     ← code, once implementation begins
```

## Implementation order (agreed, not yet started)

1. Resource envelope & persistence
2. Control Plane (Action API, Policy Engine, Operation Tracker, Audit Log)
3. Action Catalog
4. Event Bus
5. Resource Manager
6. Resource Graph
7. Configuration & Secrets
8. Deployment Engine
9. One Kubernetes Deployment Provider
10. The Vertical Slice, end-to-end (`docs/01_design/VERTICAL_SLICE_MILESTONE.md`)

Technology-tier decisions (concrete products — database, message broker,
secret backend) are deliberately deferred until after this pass, so
they're grounded in a running platform rather than made theoretically.
