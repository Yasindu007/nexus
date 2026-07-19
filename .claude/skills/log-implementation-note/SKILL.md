---
name: log-implementation-note
description: Append one observation to IMPLEMENTATION_NOTES.md's "Open observations" section in the file's documented format. Use during implementation when something surprising, ambiguous, or gap-shaped comes up but doesn't warrant stopping to amend architecture docs immediately.
tools: Read, Edit
---

# Log Implementation Note

Append a single entry to the repo-root `IMPLEMENTATION_NOTES.md` under
"Open observations," in exactly the format the file itself documents at the
top: **date, stage from the implementation order, observation, initial guess
at category.**

## Workflow

1. Read `IMPLEMENTATION_NOTES.md`'s header comment for the current format —
   don't assume it hasn't evolved since this skill was written.
2. Determine the current implementation stage from `README.md` /
   `ARCHITECTURE_VERSION.md`'s 10-step order (e.g. "Step 5 — Resource
   Manager"). If unclear from context, ask rather than guess.
3. Write the entry as a new bullet/subsection under "Open observations,"
   with:
   - **Date** (today, absolute — not "recently")
   - **Stage** (which of the 10 implementation steps this came up during)
   - **Observation** — what was surprising or ambiguous, stated as a fact,
     not yet a conclusion.
   - **Initial category guess** — one of: Bug / Implementation detail /
     Technology choice / Genuine architectural gap. This is a first guess,
     not a commitment — `triage-implementation-notes` will confirm or revise
     it later.
4. Do not edit any architecture document in the same pass. This skill's only
   job is capturing the observation cheaply, in the moment, so it isn't lost
   — not resolving it. Resolution happens later via
   `triage-implementation-notes`.
5. Do not remove or reorder existing entries — only append.

## Non-goals

Don't reach for `decision-log-entry` or `architecture-review-checklist` from
here even if the observation looks like an obvious architectural gap —
logging it and triaging it are deliberately separate steps so implementation
isn't interrupted every time something looks gap-shaped in the moment.
