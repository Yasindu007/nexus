---
name: architecture-review-checklist
description: Run NEXUS's Architecture Review Checklist against a proposed change before it touches Foundation, Design, or Services docs. Use before any new architectural idea, before decision-log-entry, and before amending a soft-frozen Design/Services document.
tools: Read, Grep
---

# Architecture Review Checklist

Run `docs/00_foundation/ARCHITECTURE_REVIEW_CHECKLIST.md` against a proposed
change, and report a clear pass/fail per item — don't just summarize, actually
check each box against the current state of the docs.

## Workflow

1. Read `docs/00_foundation/ARCHITECTURE_REVIEW_CHECKLIST.md` for the current
   checklist (it's short and may have grown items since this skill was
   written — don't hardcode the list here).
2. For each item, actually verify it against the real documents, don't
   assume:
   - **Principle check** — grep `ARCHITECTURAL_PRINCIPLES.md` for anything
     the proposal might conflict with.
   - **Decision check** — grep `DECISION_LOG.md` for related `D-0NN` entries
     the proposal might contradict. If it does, it must *supersede* that
     entry explicitly (new cross-referenced entry), never silently override.
   - **Existing pattern check** — could Provider, Policy, Resource, Action,
     Reconciliation, or Event already express this instead of a new concept?
   - **Right document check** — is this actually architecture, or
     implementation/product/UX detail that belongs elsewhere (Design doc,
     `IMPLEMENTATION_NOTES.md`, a future `TECHNOLOGY_DECISIONS.md`)?
   - **Glossary check** — grep `GLOSSARY.md` for the term(s) involved; flag if
     a new term needs a Canonical Identifier.
   - **AKB check** — does this change one of the five load-bearing decisions
     or the Section 4 walkthrough in `ARCHITECTURE_KNOWLEDGE_BASE.md`? If so,
     it must be updated in the same pass as the Decision Log entry.
   - **Certainty check** — if still genuinely uncertain after the above,
     the right output is an `OPEN_QUESTIONS.md` entry or a proposed ADR, not
     an inline decision buried in a Design document.
3. Report per-item pass/fail/uncertain, not just an overall verdict — the
   caller (often the `decision-log-entry` skill, or a human amending a
   soft-frozen Design/Services doc) needs to know *which* check to address if
   something fails.

## When this gates other work

- `decision-log-entry` runs this before drafting any new entry.
- `triage-implementation-notes` runs this before chaining an observation into
  a Decision Log entry.
- Any direct edit to a Design or Services document (both "soft-frozen" —
  amendable only for a genuine gap) should run this first per the
  Governance rules in `CLAUDE.md`/`README.md`.
