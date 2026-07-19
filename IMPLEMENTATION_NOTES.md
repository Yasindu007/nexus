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

- **2026-07-19** — Step 2 (Control Plane). `policy.Engine`'s RBAC scope-walk
  only resolves `Organization` and specific-`Resource` scope; `Team`/
  `Project`/`Environment` scopes are representable in `RoleAssignmentSpec`
  (so no future data migration is needed) but nothing walks them yet, since
  Resource Manager (Step 5) doesn't exist to supply real parent-chain data.
  Initial category guess: Implementation detail — expected to be resolved by
  Resource Manager/Resource Graph (Steps 5–6) adding the walk, not by
  changing `RoleAssignmentSpec`'s shape.

- **2026-07-19** — Step 2 (Control Plane). `Role` (`OrganizationOwner` /
  `Contributor` / `Viewer`) is a small, fixed, in-process Go enum rather than
  a persisted Resource kind — `RoleAssignment` is the persisted kind instead.
  A literal "Role as a Resource" hits a bootstrap problem: every
  `resource.CreateInput` requires a non-nil `OrganizationID`, but a Role is
  conceptually platform-wide and predates any Organization. Initial category
  guess: Implementation detail, but flag for revisit if tenant-custom roles
  are ever needed — that would likely force Role to become a real Resource
  kind and reopen this bootstrap question properly.

- **2026-07-19** — Step 2 (Control Plane). Core Resource Model §2.1
  documents that an Organization's `Metadata.OrganizationID` equals its own
  `Metadata.ResourceID`, but Step 1's `resource.Repository.Create` always
  generates `ResourceID` internally and has no way to accept a
  caller-supplied ID, so `vslice.CreateOrganization` cannot actually satisfy
  that invariant — it passes a throwaway UUID for the required field instead
  and every downstream consumer (the bootstrap `RoleAssignment`, subsequent
  `CreateProject` calls, etc.) keys off the created Resource's real
  `ResourceID`, not its `OrganizationID` field. Initial category guess:
  Genuine architectural gap — Resource Manager (Step 5) needs to either
  extend `Repository.Create` to accept an optional pre-generated ID for
  self-referential kinds, or the self-reference invariant needs to be
  dropped/reworded in Core Resource Model §2.1.

- **2026-07-19** — Step 2 (Control Plane). `operation.Tracker` is the one
  Step 2 component that calls `resource.Repository.UpdateStatus` directly —
  Step 1's `Repository` doc comment frames that method as something "the
  Action API (Step 2) should never need to import a path capable of
  calling." Operations have no reconciliation loop and no future Resource
  Manager owner (the Blueprint assigns "Operation records" to the Control
  Plane itself), so this was treated as a narrow, intentional exception
  rather than a violation. Initial category guess: Implementation detail —
  worth the Step 1 author's explicit confirmation that this reading is
  correct.

- **2026-07-19** — Step 2 (Control Plane). `identity.InsecureDevResolver` is
  a deliberate, temporary authentication bypass (any caller can claim any
  identity via an unsigned debug header), gated behind
  `NEXUS_INSECURE_DEV_AUTH=true` at startup. It must be replaced by a real
  D-017-backed resolver before any non-development deployment. Initial
  category guess: Implementation detail (tracked, not forgotten) — becomes
  a blocking dependency once Identity Provider integration is built.

- **2026-07-19** — Step 2 (Control Plane). `vslice.DeployApplication`'s
  Operation completes via an in-process goroutine immediately after
  recording desired state, not real asynchronous work — there is no
  Deployment Engine yet to actually do anything. The `Create → Running →
  Succeeded`, polled-via-`GetOperation` code path is real; only the "work"
  is instantaneous. Deployment Engine (Step 8) is expected to replace only
  this handler's body, not `IsLongRunning`/the Handler signature. Initial
  category guess: Implementation detail.

- **2026-07-19** — Step 2 (Control Plane). `GetResourceGraph` (one of the
  Vertical Slice milestone's ~9 actions) was deliberately left unregistered
  this step — no dependency/relationship-edge data model exists anywhere in
  Step 1's envelope, and there's no 501-style error code in
  `API_STANDARDS.md` to invent for "not implemented." It correctly 404s as
  `ACTION_NOT_FOUND` today. Initial category guess: Implementation detail —
  resolved by registering it once Resource Graph (Step 6) exists.

- **2026-07-19** — Step 2 (Control Plane). `vslice.CreateOrganization`
  creates an Organization Resource, then separately grants a bootstrap
  `RoleAssignment` — two non-atomic `resource.Repository.Create` calls
  (Step 1's Repository deliberately never spans more than one aggregate per
  transaction). A crash between the two would strand an org nobody can
  administer. Accepted as a known gap for Step 2; real cross-aggregate
  atomicity is expected to arrive with sagas once the Event Bus (Step 4)
  exists. Initial category guess: Implementation detail.

- **2026-07-19** — Step 2 (Control Plane), found during the mandatory
  security-review pass. `internal/httpapi`'s generic action-invocation route
  fetches the target resource (to resolve its Organization for policy
  evaluation) before policy evaluation runs, so any authenticated caller can
  distinguish "resource doesn't exist" (404) from "resource exists in
  another tenant" (403, reached only after the existence/kind check passes)
  for arbitrary UUIDs — a low-impact existence/kind oracle, not a content
  leak. Not fixed: doing so would mean deviating from `API_STANDARDS.md`'s
  documented distinct `RESOURCE_NOT_FOUND`/`POLICY_DENIED` codes, which is a
  soft-frozen design doc. Initial category guess: Genuine architectural gap
  if tenant-isolation requirements ever demand uniform 404s — would need a
  Decision Log entry, not a silent handler change.

- **2026-07-19** — Step 2 (Control Plane). `idempotency_keys` has no
  TTL/expiry column or cleanup job — every Idempotency-Key ever presented is
  retained forever. Fine at Vertical Slice volume; flagged before any real
  production load. Initial category guess: Implementation detail.

- **2026-07-19** — Step 2 (Control Plane). `resource.Metadata.CreatedBy`/
  `OwnerID` are bare `uuid.UUID` fields, but D-012/D-017 frame the caller
  space as "User or AI Agent" — an AI agent's `aiAgentId` is stored in a
  field Step 1's own doc comments describe as "User or Team," with nothing
  distinguishing which kind of identity actually created/owns a Resource.
  Initial category guess: Genuine architectural gap, but low urgency — worth
  a future Decision Log topic for Step 1's envelope rather than a change now.

- **2026-07-19** — Step 2 (Control Plane). `policy.Engine`'s
  `assignmentsForCaller` lists every `RoleAssignment` in an Organization
  (up to `PageSize: 500`) and filters client-side for the caller's subject,
  on every single Platform Action invocation — no server-side filter on
  subject, no caching, and entries past the first 500 are silently never
  considered. Harmless at Vertical Slice scale; found during code review.
  Initial category guess: Implementation detail — revisit once real tenants
  can accumulate many RoleAssignments.

---

## Resolved

_(triaged entries move here with their disposition: Bug / Implementation
detail / Technology choice / Architectural gap → \[document, section\]
if the last one)_

---
