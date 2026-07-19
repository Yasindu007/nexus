---
name: decision-log-entry
description: Draft a new NEXUS Decision Log entry (auto-numbered D-0NN) in the established Title/Status/Decision/Rationale/Implications shape. Use when an architecture decision has been made or an Open Question is being resolved. Gated by the architecture-review-checklist skill.
tools: Read, Edit, Grep
---

# Decision Log Entry

Draft a new entry in `docs/00_foundation/DECISION_LOG.md`, following the exact
shape every existing entry uses. This skill only *drafts and appends* — it does
not decide the architecture question itself; the user (or the conversation
that led here) supplies the decision, rationale, and implications.

## Workflow

1. **Find the next number.** Grep `docs/00_foundation/DECISION_LOG.md` for
   `^## D-\d+` and take the highest number + 1. Never reuse or renumber an
   existing entry.
2. **Gate it.** Before drafting, run the `architecture-review-checklist` skill
   against the proposed decision. If it fails any check (violates a Principle,
   contradicts an existing Decision without superseding it, invents a new
   pattern an existing one already covers), stop and surface that — don't
   draft an entry that won't survive review.
3. **Match the shape exactly.** Every entry has:
   - `## D-0NN — <Title>` (append `(resolves OQ-0NN)` in the heading if this
     closes an Open Question — see D-022, D-023 for the pattern)
   - `**Status:** Accepted`
   - `**Decision:**` — the decision itself, stated precisely enough that a
     reader doesn't need the discussion that produced it.
   - `**Rationale:**` — *why*, referencing `ARCHITECTURAL_PRINCIPLES.md` or
     prior Decisions where the reasoning leans on them.
   - `**Implications:**` — a bullet list of concrete downstream effects:
     which documents are (or explicitly are *not*) affected, which existing
     Decisions stay unchanged, whether a new Glossary term is needed.
4. **Append, don't edit history.** Insert the new entry after the last
   existing entry, above the final `---`. Never modify the text of an
   existing accepted Decision — if this entry supersedes one, say so
   explicitly in Implications and reference it by ID.
5. **If this resolves an Open Question:** after appending, remind the user
   (or do it directly if asked) to update `docs/00_foundation/OPEN_QUESTIONS.md`
   — remove the question's body and add `OQ-0NN → D-0NN` to the "Resolved
   since last revision" list at the top of the file.
6. **Check AKB drift.** If the decision changes one of the five load-bearing
   decisions or the mental-model walkthrough in
   `ARCHITECTURE_KNOWLEDGE_BASE.md` Section 4, update that section in the same
   pass — don't let it drift out of sync.

## Non-goals

Don't use this skill to *make* an architecture decision — that reasoning
should already have happened in conversation. This skill's job is getting the
decision into the Log correctly and consistently, not adjudicating whether
it's a good decision.
