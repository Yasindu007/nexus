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
  `assignmentsForCaller` lists every `RoleAssignment` in an Organization and
  filters client-side for the caller's subject, on every single Platform
  Action invocation — no server-side filter on subject, no caching. The
  pagination-drop correctness bug this entry originally also flagged is
  fixed (see Resolved below); this remaining efficiency concern is harmless
  at Vertical Slice scale. A cheap fix is available without a schema change:
  `resource.Repository.List` already supports server-side filtering via
  `ListOptions.LabelSelector` (JSONB containment) — `policy.GrantRoleAssignment`
  would need to set a `subject` label at grant time. Initial category guess:
  Implementation detail — revisit once real tenants can accumulate many
  RoleAssignments.

- **2026-07-19** — Step 2 (Control Plane), found during code review.
  `internal/httpapi`'s Idempotency-Key handling (API Standards §5) does
  Lookup-then-execute-then-Store with no atomic claim step: two concurrent
  requests carrying the same key can both miss the Lookup and both execute
  the underlying action before either Store call runs, so `CreateSecret`/
  `CreateProject`/`DeployApplication` etc. can be double-executed under a
  retry race. The Store's own unique constraint deduplicates the *stored
  record* (the losing Store call is silently swallowed,
  `idempotency/postgres/repository.go`), but not the double execution that
  already happened. A correct fix needs an atomic claim-before-execute step
  (e.g. an `INSERT ... ON CONFLICT` placeholder row the second concurrent
  request detects and either waits on or reports as in-progress) — a real
  interface and control-flow change, not a one-line fix, so deliberately not
  rushed in Step 2. Initial category guess: Genuine architectural gap for the
  Idempotency-Key contract's atomicity, worth resolving before any concurrent
  production traffic reaches this path.

- **2026-07-19** — Step 2 (Control Plane), found during code review. Seven
  `internal/vslice/*.go` handlers (organization, project, environment,
  application, database, configpack, secret) repeat an identical
  `resource.CreateInput` boilerplate block (`ManagementMode`/`OwnerID`/
  `CreatedBy`/`InitialStatus`), varying only `Kind`/`Name`/`OrganizationID`/
  `Spec`. A shared constructor (e.g. `newPlatformManagedResource(kind, orgID,
  name, subject, spec)`) would collapse this to one call site per handler.
  Initial category guess: Implementation detail — cleanup candidate, no
  behavior change, safe to defer past Step 2.

- **2026-08-09** — Step 4 (Event Bus). `eventbus/postgres.EventBus.Publish`
  is called as a separate statement after `operation.Tracker.Complete`/`Fail`
  already committed (`dispatcher.go`'s `runAsync`), not inside the same
  transaction as the mutation that caused the event. A crash in the window
  between the two would leave the Operation in a terminal phase with no
  corresponding event ever published — the log has no record something
  happened. Fixing this needs a shared `pgx.Tx` threaded through
  `operation.Tracker`/`resource.Repository` into `Publisher.Publish`, which
  is Resource-Manager-shaped work (Step 5), not an Event Bus mechanism
  change. Initial category guess: Genuine architectural gap (true
  transactional-outbox coupling), but expected to be resolved by Step 5's
  design rather than a Step 4 fix.

- **2026-08-09** — Step 4 (Event Bus). `dispatcher.invokeSynchronous` never
  publishes any event — only the long-running path
  (`invokeLongRunning`/`runAsync`) does, and only ever the single hardcoded
  `"OperationUpdated"` event type. System Architecture §8 Runtime Invariant
  3 ("every state-changing mutation emits at least one event") is therefore
  currently violated for every synchronous Platform Action. Wiring
  per-action-type domain events (D-008's past-tense naming convention,
  e.g. `ApplicationCreated`) is catalog-shaped work belonging to each
  action's owning service in Steps 5+, not Step 4's bus-mechanism scope.
  Initial category guess: Implementation detail — expected to close
  gradually as each owning service (Resource Manager, Configuration &
  Secrets, etc.) registers its own actions with real event emission, not a
  single fix.

- **2026-08-09** — Step 4 (Event Bus), found during the mandatory
  `/code-review` pass. `eventbus/postgres.Consumer`'s cursor
  (`event_consumer_cursors.last_sequence`) is a single scalar per consumer
  group, not per-event gap-tracking: `Ack(ev)` sets the cursor to
  `ev.Sequence` (floored at its current value via `GREATEST`, so it can't
  move backward), which means acking a later event before an earlier one
  from the same `Fetch` batch is resolved silently skips the earlier one —
  it can never be redelivered once the cursor passes it. The same applies
  when a later event is dead-lettered (`Fail` advances the cursor past it):
  an earlier, still-unresolved event in the same batch is skipped too.
  Documented as a caller obligation on `eventbus.Consumer`'s doc comments
  (resolve events in ascending `Sequence` order) and in the
  `event_consumer_cursors` migration comment, rather than enforced by the
  API. A full fix needs real per-event gap-tracking (e.g. a bitmap/set of
  specifically-acked sequences beyond the contiguous cursor, similar to how
  a production message broker tracks in-flight/unacked messages per
  partition) — no real consumer exists yet (Resource Manager, Step 5, is
  the first), so building that now would be speculative. Initial category
  guess: Genuine architectural gap in the Consumer contract's robustness,
  worth resolving — likely by Step 5, once a real consumer's actual usage
  pattern (single-event-at-a-time vs. genuinely concurrent batches) is
  known — rather than guessing the right shape now.

- **2026-08-09** — Step 5 (Resource Manager). The approved Step 5 plan's
  outbox design specified `outbox/postgres.Relay` using
  `SELECT ... FOR UPDATE SKIP LOCKED` with a transaction held across each
  batch row's `Publish()` call. Implemented instead with no locking clause
  at all (a plain `SELECT ... ORDER BY created_at LIMIT $1`, no transaction
  held across `Publish`): holding a Relay transaction open while each row's
  `Publish()` call opens its own nested transaction against the same pool
  (`eventbus/postgres.EventBus.Publish`'s advisory-lock mechanism) risked
  connection-pool exhaustion under a small pool size. `SKIP LOCKED`
  protection only matters once more than one `Relay` instance can poll the
  same table concurrently; Step 5 runs exactly one `Relay.Run` goroutine in
  the single `cmd/controlplane` process — the same single-process scope
  `internal/reconcile.Loop` is built around — so no two passes ever overlap
  by construction. Initial category guess: Implementation detail (a
  scoped-down concurrency-safety mechanism matching Step 5's actual
  deployment topology, not a new architectural gap) — real claim/lease
  locking becomes necessary the moment a second `Relay` instance exists
  (horizontal scaling), at which point it's a straightforward addition to
  this same `Relay`, not a redesign.

- **2026-08-09** — Step 5 (Resource Manager). `eventbus/consumer.go`'s
  `Consumer` interface doc comment claimed "Resource Manager (Step 5) is
  the first real implementer" of `Consumer` — a stale, pre-spec guess
  written the day Step 4 (Event Bus) shipped, before
  `RESOURCE_MANAGER.md` existed to check it against.
  `RESOURCE_MANAGER.md` §6 is explicit: "Consumes: nothing from the
  Integration Event bus... reconciliation's 'observe current state' step
  watches Deployment/Capability Providers directly" — a technical
  polling/watch relationship against infrastructure, not a domain-event
  subscription. Resource Manager (Step 5, just implemented) in fact never
  imports `internal/eventbus` at all — its reconciliation loop
  (`internal/reconcile.Loop`) polls `resource.Repository` directly,
  matching the spec. Fixed in the same pass: the doc comment now names
  Resource Graph (Step 6) as the expected first real implementer, since
  that's what needs the `<Kind>Created/Updated/Deleted/Archived` stream
  Resource Manager now emits via its outbox. Two older open observations
  above (the 2026-07-19/2026-08-09 Step 2 and Step 4 entries about
  `Consumer`'s gap-tracking robustness) still reference the old "Resource
  Manager is the first consumer" assumption in their own text — left
  as-is per this skill's own rule against editing past entries; a future
  triage pass should reconcile the cross-reference. Initial category
  guess: Bug, fixed (a doc-comment-only correction, no behavior change —
  `eventbus.Consumer` itself was never actually implemented anywhere yet,
  so nothing depended on the stale claim).

- **2026-08-09** — Step 5 (Resource Manager), found by the mandatory
  `/code-review` pass on the finished Step 5 diff. Four findings
  deliberately not fixed now, each a real but low-severity/scope-
  appropriate tradeoff:

  1. TOCTOU race in `CreateEnvironment`'s (and `environmentSpecSchema`'s,
     for `UpdateResource`) Project existence/same-organization check: the
     check runs via a plain `repo.Get` outside the transaction that later
     performs the actual Create/Update, so a Project archived/deleted by
     a concurrent request between the check and the commit leaves a
     dangling `projectId` reference with no FK constraint to catch it. A
     real fix needs the check re-run inside the same transaction (e.g.
     via `txRepo`), which `Manager.CreateResource` doesn't currently
     expose a hook for. Initial category guess: Implementation detail —
     narrow window, a data-integrity nicety rather than a security
     bypass, consistent with the already-accepted non-atomic
     `CreateOrganization`+`GrantRoleAssignment` gap logged above
     (2026-07-19, Step 2).
  2. `outbox/postgres.Relay.relayOne` issues one `DELETE` per
     successfully-published row instead of batching deletes for a full
     batch into one statement, capping relay throughput at
     `DefaultRelayBatchSize=50` sequential round-trips per poll. Initial
     category guess: Implementation detail — no load has been observed
     to make this matter yet, deliberately not optimized ahead of need.
  3. `reconcile.Loop.ReconcileOne` always calls
     `resource.Repository.UpdateStatus` (a real CAS write bumping
     `resource_version`) every cycle for every reconciled Resource, even
     when the produced Status is byte-identical to what's stored — pure
     steady-state churn once a real, always-passing Reconciler exists.
     Initial category guess: Implementation detail — a real Reconciler
     (Step 8+) computing a genuine diff naturally avoids this by only
     calling `UpdateStatus` when something changed; not worth an
     equality-check optimization in the kind-agnostic `Loop` itself ahead
     of a real caller.
  4. `resourcemanager.Manager`'s four mutation methods
     (`CreateResource`/`UpdateResource`/`ArchiveResource`/
     `SetManagementMode`) repeat near-identical
     RunInTx-call-then-enqueue-then-unwrap-error boilerplate; the three
     `Create{Organization,Project,Environment}` handlers similarly repeat
     a near-identical `resource.CreateInput{ManagementMode, OwnerID,
     CreatedBy, InitialStatus}` literal. Initial category guess:
     Implementation detail — cleanup candidate, no behavior change; the
     second half of this is the same duplication already flagged for
     vslice's original seven handlers in the 2026-07-19 Step 2 entry
     above, now also true of resourcemanager's three.

---

## Resolved

_(triaged entries move here with their disposition: Bug / Implementation
detail / Technology choice / Architectural gap → \[document, section\]
if the last one)_

- **2026-07-06** — Step 1 (Resource envelope & persistence). Core Resource
  Model §2.1's Metadata table had no generic `parentId` field, but §8 wants
  Resource name uniqueness scoped to the "immediate parent" — finer than
  the one universal tenant field the envelope carried (`organizationId`).
  Initial guess (logged here at the time): likely resolved by Resource
  Manager (Step 5) layering finer-grained uniqueness on top of the generic
  floor, "not by adding a generic `parentId` field to the base envelope."
  → **Architectural gap, resolved the other way** — **D-024** (Resource
  Envelope Parent Scope), decided during Step 5 planning, adds
  `parentResourceId` to the base envelope after all (via
  `architecture-review-checklist` + this Decision), specifically because a
  generic field also serves `policy.Engine`'s RBAC scope-walk and the
  Resource Graph (Step 6) without further schema changes — see D-024 for
  the full reasoning and its explicit scoping against D-018.

- **2026-08-09** — Step 4 (Event Bus), found by CodeRabbit's PR review.
  `event_log.sequence` (`GENERATED ALWAYS AS IDENTITY`) is allocated at
  `INSERT` time, not `COMMIT` time — two concurrent `Publish` transactions
  could commit out of allocation order, so a `Fetch` landing in that window
  could observe the higher sequence while the lower one was still
  invisible under MVCC. Once a consumer's cursor advanced past that gap,
  the lower-sequence event was permanently unreachable — a silent
  at-least-once violation, and concretely reachable today since
  `dispatcher.go`'s `runAsync` already runs each long-running action's
  completion in its own goroutine. → **Bug, fixed**: `Publish` now takes a
  transaction-scoped `pg_advisory_xact_lock` before its `INSERT`,
  serializing every `Publish` call so `sequence` values become visible in
  the same order they're allocated. Regression-tested in
  `eventbus/postgres/eventbus_test.go`'s
  `TestEventBus_Publish_ConcurrentPublishesPreserveOrder` (20 concurrent
  `Publish` calls, asserts a contiguous, gap-free sequence — passes under
  `-race`). Also fixed in the same pass: `runAsync`'s panic-recovery path
  called `ops.Fail` directly without ever publishing an event (only the
  normal error path did), and both `Publish` call sites discarded their
  error return with no logging — both closed by extracting a shared
  `failOperationAndPublish`/`publishOperationUpdated` helper pair used by
  every terminal-transition path, including panic recovery.

- **2026-07-19** — Step 2 (Control Plane). Core Resource Model §2.1
  documents that an Organization's `Metadata.OrganizationID` equals its own
  `Metadata.ResourceID`, but Step 1's `resource.Repository.Create` always
  generated `ResourceID` internally with no way to accept a caller-supplied
  ID, so `vslice.CreateOrganization` couldn't satisfy that invariant and
  passed a throwaway UUID for the required field instead. → **Bug, fixed**:
  added an optional `CreateInput.ResourceID *uuid.UUID` (nil → generate as
  before, every other kind unaffected) honored by both
  `resource/postgres.Repository.Create` and the `resourcetest` fake;
  `vslice.CreateOrganization` now pre-generates one ID and passes it as both
  `ResourceID` and `OrganizationID`, so the invariant holds exactly as
  documented instead of leaving an inert field. No Core Resource Model
  change needed.

- **2026-07-19** — Step 2 (Control Plane), found during the mandatory
  code-review pass. `CancelOperation` could never succeed through the real
  HTTP API: `GetOperation`'s response never exposed `resourceVersion`, so a
  client had no way to construct a correct `If-Match` header, and the
  dispatcher defaulted `ExpectedVersion` to 0 when the header was absent
  while every Operation is created at `ResourceVersion=1` — the CAS always
  mismatched. → **Bug, fixed**: `operationView` now includes
  `resourceVersion`. `TestTracker_Cancel` had only exercised `Tracker.Cancel`
  directly with the version already known, never the real HTTP flow, which
  is why this wasn't caught earlier.

- **2026-07-19** — Step 2 (Control Plane), found during the mandatory
  code-review pass. `policy.matchScope`/`roleCanInvoke` never checked that an
  invoked action's `Definition.TargetKinds` relates to a Resource-scoped
  grant's actual resource kind, so — once any Resource-scope grant exists —
  a narrow single-resource grant (e.g. Contributor on one Environment) could
  authorize an unrelated, organization-wide creation action
  (`invokeGenericHandler` only validated the URL resource's kind, not the
  invoked action's own target kind). Not yet reachable via the current
  bootstrap flow (nothing grants Resource-scope RoleAssignments today), but
  a real gap in the authorization boundary itself. → **Bug, fixed**:
  `invokeGenericHandler` now looks up the action Definition and rejects
  (404 `ACTION_NOT_FOUND`) before dispatch if its `TargetKinds` doesn't
  include the URL-resolved resource kind.

- **2026-07-19** — Step 2 (Control Plane), found during the mandatory
  code-review pass. Three `dispatcher.Invoke`/`invokeLongRunning` exit paths
  skipped the Audit Log entirely, contradicting Control Plane Spec §6's
  "every invocation is audited": an unregistered `actionType`, a
  `policy.Engine.Evaluate` internal error, and an `operation.Tracker.Create`
  failure after an already-approved policy decision. → **Bug, fixed**: all
  three paths now append an audit record (`DecisionDeny`/`ErrorCode`
  appropriately for the first two — the caller was never actually judged
  allow/deny, so this fails closed rather than leaving no trace;
  `DecisionAllow` with `ErrorCode: "INTERNAL"` for the third, matching how
  `invokeSynchronous` already audits a Handler failure). `invokeLongRunning`'s
  success-path audit call was also refactored to reuse the `appendAudit`
  helper instead of hand-building an `audit.Record` inline, removing the
  drift risk code review flagged between the two shapes.

- **2026-07-19** — Step 2 (Control Plane), found during the mandatory
  code-review pass. `assignmentsForCaller` fetched only the first page
  (`PageSize: 500`) of an Organization's RoleAssignments and never followed
  `ListResult.NextCursor` — a genuine correctness bug, not just a cost one:
  past 500 RoleAssignments in one Organization, legitimate grants became
  silently invisible to every `Evaluate` call, producing an incorrect
  `POLICY_DENIED` with no error signal. → **Bug, fixed**: `assignmentsForCaller`
  now loops until `NextCursor` is empty. The separate, still-open efficiency
  concern (client-side subject filtering, no caching) is logged above under
  Open observations.

- **2026-07-19** — Step 2 (Control Plane), found during the mandatory
  code-review pass. Two related error-mapping gaps, both stemming from
  `CreateInput.ResourceID` making a primary-key collision reachable for the
  first time (previously `ResourceID` was always internally generated, so
  it never happened): (1) the `resourcetest` in-memory fake silently
  overwrote an existing entry on a `ResourceID` collision instead of
  erroring, unlike the real Postgres `resource_id PRIMARY KEY` constraint;
  (2) `postgres.Repository`'s `isUniqueViolation` unconditionally mapped
  every unique-constraint violation to `resource.ErrNameConflict`, so a
  `ResourceID` collision would have been misreported as a name conflict. →
  **Bug, fixed**: added `resource.ErrResourceIDConflict`; the fake now
  checks for an existing entry before writing; the Postgres repository now
  distinguishes the `resources_pkey` constraint from the
  `resources_org_kind_name_active_idx` one via `pgErr.ConstraintName`.

- **2026-07-19** — Step 2 (Control Plane), found by the mandatory
  `/security-review` pass. The Idempotency-Key cache key
  (`key, actionType, callerSubjectID, organizationID`) didn't include the
  target resource — a caller holding a Resource-scope grant restricted to
  one resource (no organization-wide grant) could reuse the same
  Idempotency-Key against a *different* resource of the same actionType and
  have the first resource's cached success replayed for the second, with
  `policy.Engine.Evaluate` never invoked for the real request. This is
  distinct from the still-open Idempotency-Key TOCTOU race logged above
  (double-execution under concurrent retries) — this was a missing scoping
  dimension on an otherwise-working cache, not a race. → **Bug, fixed**:
  added `targetResourceID` to `idempotency.Store`'s interface, the Postgres
  implementation, and the `idempotency_keys` table's primary key
  (`uuid.Nil` for creation-style actions, matching
  `dispatcher.InvokeRequest.TargetResourceID`'s existing convention).
  Regression-tested in `internal/idempotency/postgres/repository_test.go`'s
  `TestRepository_Lookup_DoesNotCrossTargetResource`. This is also the first
  test coverage `internal/idempotency` has had — extracted the
  testcontainers/migration bootstrap into a new shared `internal/dbtest`
  package rather than duplicating it a third time (the exact trigger
  condition `audit/postgres/testhelpers.go`'s own comment had named);
  `audit/postgres` now uses the shared helper too, `resource/postgres`'s
  own copy is left untouched (soft-frozen, Step 1).

- **2026-08-09** — Step 2 (Control Plane), found by CodeRabbit's automated
  review on PR #13 (posted after merge, never triaged until now).
  `policy.matchScope` returned `ok=false` both when no RoleAssignment
  existed at a given scope *and* when one existed but didn't grant the
  invoked action — `Engine.Evaluate` couldn't tell the two apart, so a
  Resource-scope grant that existed but denied (e.g. Viewer, insufficient
  for a mutation) incorrectly fell through to a broader Organization-scope
  grant that allowed it, backwards from Core Resource Model §7's "most
  specific explicit grant found... broader scopes don't override a more
  specific grant." → **Bug, fixed**: `matchScope` now returns a `matched`
  bool distinguishing "no assignment at this scope" from "an assignment
  exists but doesn't grant this action"; `Evaluate` treats `matched=true`
  as authoritative regardless of `Allowed`, never falling through in that
  case. Regression-tested in `engine_test.go`'s
  `TestEngine_ResourceScopeDenyIsAuthoritative`.

- **2026-08-09** — Step 2 (Control Plane), found by the same CodeRabbit
  pass. `policy.findAssignment` (used by `GrantRoleAssignment`'s idempotent
  re-grant path) only read the first 500 RoleAssignments and never followed
  `NextCursor` — the same class of bug already fixed in
  `assignmentsForCaller`, but a distinct function that didn't get the same
  fix. → **Bug, fixed**: `findAssignment` now loops until `NextCursor` is
  empty, matching `assignmentsForCaller`'s pattern. Regression-tested in
  the new `bootstrap_test.go`'s `TestFindAssignment_FollowsPagination`.

- **2026-08-09** — Step 2 (Control Plane), found by the same CodeRabbit
  pass. `dispatcher.Invoke` defaulted `expectedVersion` to `0` whenever
  `req.ExpectedVersion` was nil (no `If-Match` header), for every action —
  since every real Resource is created at version 1, this guaranteed
  `RESOURCE_VERSION_CONFLICT` for any version-less mutation against an
  existing resource, a confusing error that looks like a genuine concurrent
  write rather than the actual problem (the header was never sent). →
  **Bug, fixed**: `Invoke` now explicitly rejects (before Policy Engine
  evaluation) a mutating, non-Query action with a non-nil
  `TargetResourceID` and no `ExpectedVersion`, returning the new
  `dispatcher.ErrPreconditionRequired` (mapped to the same `409
  RESOURCE_VERSION_CONFLICT` wire code, since the client's correct
  remediation is identical either way). Creation actions and Queries are
  unaffected. Regression-tested in `dispatcher_test.go`'s
  `TestInvoke_MutatingActionOnExistingResource_RequiresIfMatch` and
  `TestInvoke_QueryActionOnExistingResource_NoIfMatchRequired`.

- **2026-08-09** — Step 2 (Control Plane), found by the same CodeRabbit
  pass. `cmd/controlplane/main.go` never called `pool.Ping` before serving
  traffic (`pgxpool.New` only validates the DSN, it doesn't dial), so the
  server could start and accept HTTP requests against a Postgres instance
  it had never confirmed was reachable; `http.Server` also had no
  `ReadHeaderTimeout`/`ReadTimeout`/`WriteTimeout`/`IdleTimeout`, so a slow
  or stalled client could hold a connection open indefinitely. → **Bug,
  fixed**: added a bounded (`10s`) `pool.Ping` at startup that exits
  non-zero on failure, and set all four `http.Server` timeouts. Verified
  manually: a real Postgres starts and serves correctly; an unreachable
  DSN fails fast with a clear log line instead of starting silently broken.
  No automated test exists for `cmd/controlplane` (consistent with the
  rest of this package, which also has none).

- **2026-08-09** — Step 2 (Control Plane), found by the same CodeRabbit
  pass. `resource.CreateInput.Validate` never rejected a non-nil
  `ResourceID` pointer that pointed at `uuid.Nil` — that value is reserved
  elsewhere as the "no target" sentinel (e.g.
  `dispatcher.InvokeRequest.TargetResourceID`), so persisting it verbatim
  as a real Resource's own ID would have collided with that sentinel,
  breaking target/idempotency-key scoping for that resource. → **Bug,
  fixed**: `Validate` now rejects a non-nil pointer to `uuid.Nil`
  explicitly. Regression-tested in `envelope_test.go`'s
  `TestCreateInput_Validate` (new "resourceId points at uuid.Nil" case).

- **2026-08-09** — Step 2 (Control Plane). Three further CodeRabbit
  findings on PR #13 were investigated and found to already be deliberate,
  self-documented Step-2 deferrals rather than hidden gaps: `vslice.
  environment.go`'s `CreateEnvironment` not validating `ProjectID`
  exists/belongs to the same org (deferred to Resource Manager, Step 5, per
  the handler's own doc comment); `vslice.secret.go`'s `CreateSecret`
  storing the plaintext value unencrypted (deferred to Configuration &
  Secrets Service, Step 7, per the handler's own doc comment, which also
  calls for a mandatory security-review pass there); and the audit log
  having no DB-level immutability enforcement (blocked on a non-owning
  application role that doesn't exist yet, per the migration's own
  comment). No code change made for these three; noted here so they're not
  mistaken for newly-discovered gaps if CodeRabbit (or anyone) re-flags
  them later.

- **2026-08-09** — Step 2 (Control Plane), found on a second pass through
  PR #13's CodeRabbit thread (only 8 of 16 actionable comments were
  triaged the first time). Five more genuine, unaddressed findings:

  1. `dispatcher.runAsync` went straight from `PhasePending` to a terminal
     phase, never calling `d.ops.MarkRunning` before invoking the Handler
     — a poller could never observe `PhaseRunning`, contradicting the
     lifecycle `operation/tracker_test.go`'s own
     `TestTracker_PhaseTransitions` documents. → **Bug, fixed**: `runAsync`
     now calls `MarkRunning` (best-effort — a failure is logged, not
     fatal) before `def.Handler`, updating `opVersion` from its result so
     the subsequent Complete/Fail CAS targets the right version.
     Regression-tested in `dispatcher_test.go`'s
     `TestInvoke_LongRunning_TransitionsThroughRunning` (uses a
     Handler that blocks until signaled, since every other test's Handler
     completes too fast to observe an intermediate phase at all).
  2. `httpapi.mapError` had no case for `resource.ErrInvalidInput` (a
     business-rule validation failure from a synchronous Handler, distinct
     from `dispatcher.ErrInvalidInput`'s schema-level check) — `dispatcher.
     errorCodeFor` already labeled it `INVALID_INPUT` for the audit
     record, but the client saw 500 `INTERNAL`. → **Bug, fixed**: added
     the matching case. Regression-tested in the new `errors_test.go`'s
     `TestMapError_ResourceInvalidInput`.
  3. `getOperationHandler` authorized against the Operation's own resource
     ID, which nothing ever grants a Resource-scope `RoleAssignment`
     against — a caller with only a narrow Resource-scope grant on the
     resource the original long-running action targeted (sufficient to
     start it) got `403 POLICY_DENIED` polling the resulting Operation. →
     **Bug, fixed**: now authorizes against `Spec.TargetResourceIDs[0]`
     (falling back to `uuid.Nil`/Organization-scope for a creation-style
     action with no target). Regression-tested in
     `routes_operations_test.go`'s
     `TestGetOperationHandler_AuthorizesAgainstTargetResource`.
  4. `getApplicationStatusHandler` never checked the fetched resource's
     Kind before dispatching, unlike `invokeGenericHandler`'s own guard —
     investigated and found not currently exploitable
     (`vslice.GetApplicationStatus`'s Handler independently re-checks Kind
     and rejects), but still a route-level inconsistency worth closing for
     defense-in-depth. → **Bug, fixed**: added the same Kind guard
     `invokeGenericHandler` already has. Regression-tested in the new
     `routes_resources_test.go`'s
     `TestGetApplicationStatusHandler_RejectsWrongKind` (and
     `..._Succeeds`, confirming the guard doesn't over-reach).
  5. `invokeAndRespond` stored an idempotency record for every response
     status, including 5xx — a transient server error would be
     permanently replayed for every future request carrying the same
     Idempotency-Key instead of allowing a legitimate retry. → **Bug,
     fixed**: only responses below 500 are stored now. Regression-tested
     in `routes_resources_test.go`'s
     `TestInvokeAndRespond_DoesNotCacheServerErrors` (a Handler that
     always fails is called twice with the same key, proving the second
     request re-executes rather than replaying a cached 500).

---
