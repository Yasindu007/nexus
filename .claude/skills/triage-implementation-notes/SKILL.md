---
name: triage-implementation-notes
description: Periodic review companion for IMPLEMENTATION_NOTES.md. Reclassifies open observations, moves them to Resolved with a disposition, and chains genuine architectural gaps into architecture-review-checklist then decision-log-entry. Run at the end of each numbered implementation stage.
tools: Read, Edit, Grep
---

# Triage Implementation Notes

Review every entry under `IMPLEMENTATION_NOTES.md`'s "Open observations,"
assign each a final disposition, and move it to "Resolved" — per the file's
own documented triage categories.

## Workflow

1. Read `IMPLEMENTATION_NOTES.md` in full — the header comment documents the
   four categories and the expected move-to-Resolved format; treat that as
   authoritative over this skill's summary of it.
2. For each entry under "Open observations," decide its disposition:
   - **Bug** — fix it in code; note the fix location, no document changes.
   - **Implementation detail** — resolve in code/comments; doesn't rise to
     architecture.
   - **Technology choice** — belongs in the future `TECHNOLOGY_DECISIONS.md`
     once that document exists; note it there isn't one yet if so.
   - **Genuine architectural gap** — the only category that results in a
     Foundation or Design/Services document change.
3. **For genuine architectural gaps only**, chain into the other skills
   before touching any architecture document:
   a. Run `architecture-review-checklist` against the proposed change.
   b. If it passes, run `decision-log-entry` to draft the new Decision Log
      entry (minimal, well-justified, superseding rather than editing
      history).
   c. Record the resulting `D-0NN` as this entry's disposition.
4. Move each triaged entry from "Open observations" to "Resolved," keeping
   its original date/stage/observation text intact and appending its
   disposition (per the file's documented format: `Bug` / `Implementation
   detail` / `Technology choice` / `Architectural gap → [document, section]`).
   Never delete an entry — the history of what turned out *not* to be a gap
   is worth keeping too.
5. Leave "Open observations" containing only entries not yet triaged this
   pass.

## When to run

At the end of each numbered stage in the 10-step implementation order (see
`README.md` / `ARCHITECTURE_VERSION.md`), or every few weeks if a stage runs
long — matching the cadence `IMPLEMENTATION_NOTES.md` itself documents.
