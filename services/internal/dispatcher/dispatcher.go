// Package dispatcher implements the Action API's orchestration: the call
// flow from Control Plane Spec §3 tying together action.Catalog,
// policy.Engine, operation.Tracker, and audit.Repository for every Platform
// Action invocation.
package dispatcher

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/nexus-cloud-platform/nexus/internal/action"
	"github.com/nexus-cloud-platform/nexus/internal/audit"
	"github.com/nexus-cloud-platform/nexus/internal/eventbus"
	"github.com/nexus-cloud-platform/nexus/internal/identity"
	"github.com/nexus-cloud-platform/nexus/internal/operation"
	"github.com/nexus-cloud-platform/nexus/internal/policy"
	"github.com/nexus-cloud-platform/nexus/internal/resource"
)

// asyncHandlerTimeout bounds how long a long-running Handler's runAsync
// goroutine may run before the Operation is forced to PhaseTimedOut. Every
// Step 2 Handler is (fake-)synchronous and completes near-instantly; this
// exists so a future genuinely-slow Handler (once a real owning service
// exists) can't leave an Operation Running forever.
const asyncHandlerTimeout = 5 * time.Minute

// InvokeRequest is the Action API's normalized request, built by httpapi from
// the incoming HTTP request.
type InvokeRequest struct {
	ActionType       string
	Caller           identity.Identity
	OrganizationID   uuid.UUID
	TargetResourceID uuid.UUID // uuid.Nil for creation-style actions
	ExpectedVersion  *int64    // from If-Match; nil if header absent
	Input            []byte
}

// InvokeResult is the Action API's normalized response, translated by
// httpapi into the API Standards §2 envelope (200 for Synchronous, 202
// otherwise). ActionID is always populated, even when Invoke returns an
// error, so httpapi can surface it as API Standards §3's error envelope
// correlationId ("the actionId this request produced").
type InvokeResult struct {
	ActionID    uuid.UUID
	Synchronous bool
	Resource    *resource.Resource
	OperationID *uuid.UUID
	Phase       operation.Phase
}

// Dispatcher orchestrates one Platform Action invocation end to end.
type Dispatcher struct {
	actions  *action.Catalog
	policy   *policy.Engine
	ops      *operation.Tracker
	auditLog audit.Repository
	events   eventbus.Publisher
	logger   *slog.Logger
}

// New returns a Dispatcher wired to the given subsystems.
func New(actions *action.Catalog, pol *policy.Engine, ops *operation.Tracker, auditLog audit.Repository, events eventbus.Publisher, logger *slog.Logger) *Dispatcher {
	return &Dispatcher{actions: actions, policy: pol, ops: ops, auditLog: auditLog, events: events, logger: logger}
}

// Invoke runs the Control Plane Spec §3 call flow:
//
//	Action API: validate actionType exists, validate input against schema
//	Policy Engine: resolve (caller × role/AI-policy × target Resource scope)
//	  -> deny: synchronous rejection, audited, done
//	  -> allow: continue
//	owning service (Handler): execute
//	  -> completes immediately: Audit Log records result, synchronous response
//	  -> is long-running: Operation Tracker creates an Operation,
//	     synchronous response = Operation handle, Audit Log records the
//	     invocation regardless
func (d *Dispatcher) Invoke(ctx context.Context, req InvokeRequest) (InvokeResult, error) {
	actionID := uuid.New()

	def, ok := d.actions.Get(req.ActionType)
	if !ok {
		// No Definition exists to build a normal appendAudit call from (that's
		// the point being audited), so this constructs the Record directly —
		// Control Plane Spec §6 asks for every invocation to be traceable,
		// including attempts against a nonexistent actionType (e.g. probing
		// for privileged action names), not only invocations of real ones.
		d.appendAuditRecord(ctx, audit.Record{
			AuditID:           uuid.New(),
			ActionID:          actionID,
			ActionType:        req.ActionType,
			CallerUserID:      req.Caller.UserID,
			CallerAIAgentID:   req.Caller.AIAgentID,
			OrganizationID:    req.OrganizationID,
			TargetResourceIDs: nonNilTargets(req.TargetResourceID),
			Decision:          audit.DecisionDeny,
			MatchedRule:       "action not registered",
			ErrorCode:         "ACTION_NOT_FOUND",
			Timestamp:         time.Now().UTC(),
		})
		return InvokeResult{ActionID: actionID}, fmt.Errorf("%w: %s", ErrActionNotFound, req.ActionType)
	}

	if def.InputSchema != nil {
		if err := def.InputSchema.Validate(req.Input); err != nil {
			invalidErr := newInvalidInputError([]InvalidInputDetail{{Issue: err.Error()}})
			d.appendAudit(ctx, actionID, def, req.Caller, req.OrganizationID, req.TargetResourceID, audit.DecisionDeny, "input validation failed", nil, "INVALID_INPUT")
			return InvokeResult{ActionID: actionID}, invalidErr
		}
	}

	// A mutating action targeting an existing Resource must supply If-Match
	// (API Standards §4) — reject explicitly here rather than defaulting to
	// ExpectedVersion 0 below, which would silently fail CAS against any
	// real resource instead of reporting the actual problem (code-review
	// finding). Creation actions (TargetResourceID == uuid.Nil) and Queries
	// never CAS, so neither needs a version at all.
	if req.TargetResourceID != uuid.Nil && !def.IsQuery && req.ExpectedVersion == nil {
		d.appendAudit(ctx, actionID, def, req.Caller, req.OrganizationID, req.TargetResourceID, audit.DecisionDeny, "If-Match header required", nil, "RESOURCE_VERSION_CONFLICT")
		return InvokeResult{ActionID: actionID}, fmt.Errorf("%w: %s requires If-Match against an existing resource", ErrPreconditionRequired, req.ActionType)
	}

	decision, err := d.policy.Evaluate(ctx, req.Caller, def, req.OrganizationID, req.TargetResourceID)
	if err != nil {
		// A Policy Engine error (e.g. the underlying RoleAssignment list query
		// failing) is not a deny — the caller was never actually evaluated —
		// but the attempt must still be traceable (Control Plane Spec §6), and
		// fails closed (audited as denied, not silently dropped) rather than
		// leaving a caller's high-risk-action attempt with zero audit trail.
		d.appendAudit(ctx, actionID, def, req.Caller, req.OrganizationID, req.TargetResourceID, audit.DecisionDeny, "policy evaluation error", nil, "INTERNAL")
		return InvokeResult{ActionID: actionID}, err
	}
	if !decision.Allowed {
		d.appendAudit(ctx, actionID, def, req.Caller, req.OrganizationID, req.TargetResourceID, audit.DecisionDeny, decision.Reason, nil, "POLICY_DENIED")
		return InvokeResult{ActionID: actionID}, fmt.Errorf("%w: %s", ErrPolicyDenied, decision.Reason)
	}

	expectedVersion := int64(0)
	if req.ExpectedVersion != nil {
		expectedVersion = *req.ExpectedVersion
	}

	inv := action.Invocation{
		ActionID:         actionID,
		Caller:           req.Caller,
		OrganizationID:   req.OrganizationID,
		TargetResourceID: req.TargetResourceID,
		ExpectedVersion:  expectedVersion,
		Input:            req.Input,
	}

	if def.IsLongRunning {
		return d.invokeLongRunning(ctx, def, inv, decision)
	}
	return d.invokeSynchronous(ctx, def, inv, decision, req)
}

func (d *Dispatcher) invokeSynchronous(ctx context.Context, def action.Definition, inv action.Invocation, decision policy.Decision, req InvokeRequest) (InvokeResult, error) {
	result, err := def.Handler(ctx, inv)
	if err != nil {
		d.appendAudit(ctx, inv.ActionID, def, req.Caller, req.OrganizationID, req.TargetResourceID, audit.DecisionAllow, decision.MatchedRule, nil, errorCodeFor(err))
		return InvokeResult{ActionID: inv.ActionID}, err
	}

	// For a creation action, req.TargetResourceID is uuid.Nil (there was no
	// pre-existing target) — the audited target is the Resource the Handler
	// just created, not the (absent) request target, so the Audit Log
	// actually links to "what got created" per Control Plane Spec §6.
	auditTargetID := req.TargetResourceID
	if auditTargetID == uuid.Nil {
		auditTargetID = result.Resource.Metadata.ResourceID
	}
	// CreateOrganization has no parent org (req.OrganizationID is uuid.Nil) —
	// use the newly created Organization's own ResourceID as its audit
	// record's OrganizationID too, so it's findable by "all audit records
	// for org X" queries like every other action's record is.
	auditOrgID := req.OrganizationID
	if auditOrgID == uuid.Nil {
		auditOrgID = result.Resource.Metadata.ResourceID
	}
	d.appendAudit(ctx, inv.ActionID, def, req.Caller, auditOrgID, auditTargetID, audit.DecisionAllow, decision.MatchedRule, nil, "")

	res := result.Resource
	return InvokeResult{ActionID: inv.ActionID, Synchronous: true, Resource: &res}, nil
}

func (d *Dispatcher) invokeLongRunning(ctx context.Context, def action.Definition, inv action.Invocation, decision policy.Decision) (InvokeResult, error) {
	op, err := d.ops.Create(ctx, operation.CreateInput{
		OrganizationID:    inv.OrganizationID,
		ActionType:        def.ActionType,
		ActionID:          inv.ActionID,
		TargetResourceIDs: nonNilTargets(inv.TargetResourceID),
		Cancellable:       def.IsCancellable,
		CreatedBy:         inv.Caller.SubjectID(),
	})
	if err != nil {
		// The Policy Engine already returned Allow at this point — an
		// operation-creation failure is an execution failure, not a policy
		// outcome, but it must still be audited (Control Plane Spec §6:
		// "Audit Log records the invocation regardless"), the same way
		// invokeSynchronous audits a Handler failure below.
		d.appendAudit(ctx, inv.ActionID, def, inv.Caller, inv.OrganizationID, inv.TargetResourceID, audit.DecisionAllow, decision.MatchedRule, nil, "INTERNAL")
		return InvokeResult{ActionID: inv.ActionID}, fmt.Errorf("create operation: %w", err)
	}
	opID := op.Metadata.ResourceID
	inv.OperationID = &opID

	d.appendAudit(ctx, inv.ActionID, def, inv.Caller, inv.OrganizationID, inv.TargetResourceID, audit.DecisionAllow, decision.MatchedRule, &opID, "")

	go d.runAsync(def, inv, opID, op.Metadata.ResourceVersion)

	return InvokeResult{ActionID: inv.ActionID, Synchronous: false, OperationID: &opID, Phase: op.Status.Phase}, nil
}

// runAsync executes a long-running Handler and completes the Operation it
// tracks. Every Step 2 Handler is (fake-)synchronous — it does its work and
// returns before this goroutine even schedules — but the code path is real:
// a future genuinely-async Handler (once a real owning service exists, e.g.
// Deployment Engine, Step 8) drops in here with no Dispatcher change.
func (d *Dispatcher) runAsync(def action.Definition, inv action.Invocation, opID uuid.UUID, opVersion int64) {
	defer func() {
		if r := recover(); r != nil {
			d.logger.Error("action handler panicked", "actionType", def.ActionType, "operationId", opID, "panic", r)
			// context.Background(), not ctx below: by the time recover()
			// runs, the deferred cancel() for ctx's timeout has already
			// fired (defers unwind LIFO, and that defer was registered
			// after this one).
			d.failOperationAndPublish(context.Background(), opID, opVersion, fmt.Errorf("handler panicked: %v", r))
		}
	}()

	ctx, cancel := context.WithTimeout(context.WithoutCancel(context.Background()), asyncHandlerTimeout)
	defer cancel()

	// Mark Running before invoking the Handler so a poller observes the
	// documented Pending -> Running -> terminal lifecycle
	// (operation.Tracker's own TestTracker_PhaseTransitions) instead of
	// jumping straight from Pending to a terminal phase (code-review
	// finding). Best-effort: a failure here is logged, not fatal -- the
	// Handler's actual work isn't gated on this bookkeeping call
	// succeeding, and opVersion is left as-is so the subsequent
	// Complete/Fail CAS still targets a version the Operation actually has.
	if running, err := d.ops.MarkRunning(ctx, opID, opVersion, 0); err != nil {
		d.logger.Error("failed to mark operation running", "operationId", opID, "error", err)
	} else {
		opVersion = running.Metadata.ResourceVersion
	}

	result, err := def.Handler(ctx, inv)

	if err != nil {
		d.failOperationAndPublish(ctx, opID, opVersion, err)
		return
	}

	var resultRaw []byte
	if result.OperationOutcome != nil {
		resultRaw = result.OperationOutcome.Result
	}
	if _, err := d.ops.Complete(ctx, opID, opVersion, resultRaw); err != nil {
		d.logger.Error("failed to mark operation succeeded", "operationId", opID, "error", err)
	} else {
		d.publishOperationUpdated(ctx, opID)
	}
}

// failOperationAndPublish marks opID Failed and, only if that persisted,
// publishes OperationUpdated for it. Shared by runAsync's normal
// Handler-error path and its panic-recovery path — a panicking Handler must
// not silently skip event publication just because it took a different code
// path to the same terminal outcome (code-review finding, Step 4).
func (d *Dispatcher) failOperationAndPublish(ctx context.Context, opID uuid.UUID, opVersion int64, cause error) {
	if _, err := d.ops.Fail(ctx, opID, opVersion, cause); err != nil {
		d.logger.Error("failed to mark operation failed", "operationId", opID, "error", err)
		return
	}
	// Only publish once the phase transition actually persisted — a
	// subscriber must never see an event for a state change that never
	// happened (code-review finding, Step 4).
	d.publishOperationUpdated(ctx, opID)
}

// publishOperationUpdated publishes the one event type Step 2/4 emit today.
// A Publish failure is logged, not returned — event propagation is
// asynchronous and best-effort (eventbus.Publisher's own doc comment); the
// Operation's own persisted state is already the durable source of truth
// regardless of whether this publish succeeds.
func (d *Dispatcher) publishOperationUpdated(ctx context.Context, opID uuid.UUID) {
	evt := eventbus.Event{Type: "OperationUpdated", AggregateID: opID, OccurredAt: time.Now().UTC()}
	if err := d.events.Publish(ctx, evt); err != nil {
		d.logger.Error("failed to publish event", "operationId", opID, "eventType", evt.Type, "error", err)
	}
}

func nonNilTargets(id uuid.UUID) []uuid.UUID {
	if id == uuid.Nil {
		return nil
	}
	return []uuid.UUID{id}
}

func (d *Dispatcher) appendAudit(ctx context.Context, actionID uuid.UUID, def action.Definition, caller identity.Identity, organizationID, targetResourceID uuid.UUID, decision audit.Decision, matchedRule string, operationID *uuid.UUID, errorCode string) {
	d.appendAuditRecord(ctx, audit.Record{
		AuditID:           uuid.New(),
		ActionID:          actionID,
		ActionType:        def.ActionType,
		ActionVersion:     def.Version,
		CallerUserID:      caller.UserID,
		CallerAIAgentID:   caller.AIAgentID,
		OrganizationID:    organizationID,
		TargetResourceIDs: nonNilTargets(targetResourceID),
		Decision:          decision,
		MatchedRule:       matchedRule,
		OperationID:       operationID,
		ErrorCode:         errorCode,
		Timestamp:         time.Now().UTC(),
	})
}

func (d *Dispatcher) appendAuditRecord(ctx context.Context, rec audit.Record) {
	if err := d.auditLog.Append(ctx, rec); err != nil {
		d.logger.Error("failed to append audit record", "actionId", rec.ActionID, "error", err)
	}
}

// errorCodeFor maps a Handler error to the API Standards §3 error code it
// will surface as, for the audit record's ErrorCode field. httpapi's own
// error-mapping table (internal/httpapi/errors.go) is the source of truth
// for the actual HTTP response; this is a best-effort label for audit
// readability only.
func errorCodeFor(err error) string {
	var verErr *resource.ErrVersionConflict
	switch {
	case errors.Is(err, resource.ErrNotFound):
		return "RESOURCE_NOT_FOUND"
	case errors.As(err, &verErr):
		return "RESOURCE_VERSION_CONFLICT"
	case errors.Is(err, resource.ErrInvalidInput):
		return "INVALID_INPUT"
	case errors.Is(err, operation.ErrNotCancellable), errors.Is(err, operation.ErrAlreadyTerminal):
		return "ACTION_NOT_CANCELLABLE"
	default:
		return "INTERNAL"
	}
}
