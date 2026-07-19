# NEXUS — Implementation Notes

> This is a scratchpad, not architecture. Nothing here is authoritative
> and nothing here should be treated as a decision. Log observations as
> they happen during implementation; don't edit the architecture
> documents in the moment they occur to you.
>
> Review periodically (every few weeks, or at the end of each numbered
> stage in `ARCHITECTURE_VERSION.md`'s implementation order). For each
> entry, triage into exactly one of:
> - **Bug** — fix it in code, no document changes.
> - **Implementation detail** — resolve it in code/comments; doesn't
>   rise to architecture.
> - **Technology choice** — belongs in the future `TECHNOLOGY_DECISIONS.md`
>   once that document exists.
> - **Genuine architectural gap** — the only category that should ever
>   result in a Foundation or Design/Services document change, and even
>   then: minimal, well-justified, and via the same discipline used
>   throughout this repository (supersede via a new Decision, don't edit
>   history; run it against `ARCHITECTURE_REVIEW_CHECKLIST.md` first).
>
> Move triaged entries to the bottom under "Resolved," with their
> disposition noted, rather than deleting them — the history of what
> turned out *not* to be an architectural gap is worth keeping too.

---

## Open observations

- **2026-07-06** — Step 1 (Resource envelope & persistence). Core Resource
  Model §2.1's Metadata table has no generic `parentId` field, but §8 wants
  Resource name uniqueness scoped to the "immediate parent" — which is finer
  than the one universal tenant field the envelope carries
  (`organizationId`). Per-kind parent references live inside each kind's own
  `spec`, which is deferred to Resource Manager (Step 5), so the generic
  `internal/resource/postgres` Repository built in Step 1 can only enforce
  the coarser `(organizationId, kind, name)` uniqueness among non-deleted
  rows as a safe default (see the partial unique index in
  `db/migrations/0001_create_resources_table.up.sql`). Initial category
  guess: Implementation detail — likely resolved by Resource Manager (Step 5)
  layering finer-grained, kind-aware uniqueness on top of this generic
  floor, not by adding a generic `parentId` field to the base envelope.

---

## Resolved

_(triaged entries move here with their disposition: Bug / Implementation
detail / Technology choice / Architectural gap → \[document, section\]
if the last one)_

---
