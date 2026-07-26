package operation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/nexus-cloud-platform/nexus/internal/resource"
)

// ErrAlreadyTerminal indicates an attempt to transition an Operation that has
// already reached a terminal phase (Succeeded/Failed/Cancelled/TimedOut).
var ErrAlreadyTerminal = errors.New("operation: already in a terminal phase")

// ErrNotCancellable indicates an attempt to cancel an Operation whose Spec
// declares Cancellable: false (Control Plane Spec §4: "attempting to cancel
// a non-cancellable Operation is a rejected Action, not a silent no-op") —
// checked by cpactions.CancelOperation before calling Cancel. httpapi maps
// both this and ErrAlreadyTerminal to API Standards §3's 422
// ACTION_NOT_CANCELLABLE, rather than inventing a second error code the
// table doesn't define.
var ErrNotCancellable = errors.New("operation: not cancellable")

// Tracker creates and updates Operations. It is the one Step 2 component
// that calls resource.Repository.UpdateStatus directly — Step 1's Repository
// doc comment frames that method as something "the Action API (Step 2)
// should never need to import a path capable of calling"; Operations are the
// documented, narrow exception, since they have no reconciliation loop and no
// future Resource Manager owner (the Blueprint assigns "Operation records"
// to the Control Plane itself, D-021). No other Step 2 package calls
// UpdateStatus — only Tracker.
type Tracker struct {
	repo resource.Repository
}

// NewTracker returns a Tracker backed by repo.
func NewTracker(repo resource.Repository) *Tracker {
	return &Tracker{repo: repo}
}

// CreateInput is the caller-supplied shape for starting a new Operation.
type CreateInput struct {
	OrganizationID    uuid.UUID
	ActionType        string
	ActionID          uuid.UUID
	TargetResourceIDs []uuid.UUID
	Cancellable       bool
	// CreatedBy is the invoking caller's subject ID (identity.Identity.SubjectID) —
	// used as both Metadata.CreatedBy and Metadata.OwnerID, since an Operation
	// has no more meaningful owner than whoever triggered it.
	CreatedBy uuid.UUID
}

func marshalSpec(spec Spec) (json.RawMessage, error) {
	b, err := json.Marshal(spec)
	if err != nil {
		return nil, fmt.Errorf("marshal operation spec: %w", err)
	}
	return b, nil
}

func marshalStatusExtra(extra StatusExtra) (json.RawMessage, error) {
	b, err := json.Marshal(extra)
	if err != nil {
		return nil, fmt.Errorf("marshal operation status extra: %w", err)
	}
	return b, nil
}

// Create starts a new Operation in PhasePending.
//
// Name is a synthetic "op-<uuid>" value, not intended to be human-readable
// or searched (GetOperation always looks up by ID) — it exists only to
// satisfy the generic envelope's (organizationId, kind, name) uniqueness
// constraint, which has no other natural key for a kind like Operation. It
// never collides across concurrent Operations since it embeds a fresh UUID.
//
// DriftStatus is always DriftStatusUnknown (an Operation is never
// reconciled, Core Resource Model §2.3) and ManagementMode is always
// ManagementModeObservedOnly — both hardcoded here as type-level invariants,
// not left to caller discipline.
func (t *Tracker) Create(ctx context.Context, in CreateInput) (resource.Resource, error) {
	spec, err := marshalSpec(Spec{
		ActionType:        in.ActionType,
		ActionID:          in.ActionID,
		TargetResourceIDs: in.TargetResourceIDs,
		Cancellable:       in.Cancellable,
	})
	if err != nil {
		return resource.Resource{}, err
	}
	extra, err := marshalStatusExtra(StatusExtra{})
	if err != nil {
		return resource.Resource{}, err
	}

	return t.repo.Create(ctx, resource.CreateInput{
		Kind:           Kind,
		OrganizationID: in.OrganizationID,
		Name:           "op-" + uuid.New().String(),
		ManagementMode: resource.ManagementModeObservedOnly,
		OwnerID:        in.CreatedBy,
		CreatedBy:      in.CreatedBy,
		Spec:           spec,
		InitialStatus: resource.Status{
			Phase:       PhasePending,
			DriftStatus: resource.DriftStatusUnknown,
			StatusExtra: extra,
		},
	})
}

func (t *Tracker) transition(ctx context.Context, id uuid.UUID, expectedVersion int64, phase Phase, extra StatusExtra) (resource.Resource, error) {
	extraRaw, err := marshalStatusExtra(extra)
	if err != nil {
		return resource.Resource{}, err
	}
	return t.repo.UpdateStatus(ctx, id, expectedVersion, resource.Status{
		Phase:       phase,
		DriftStatus: resource.DriftStatusUnknown,
		StatusExtra: extraRaw,
	})
}

// checkNotTerminal fetches the current Operation and returns ErrAlreadyTerminal
// if it has already reached a terminal phase.
func (t *Tracker) checkNotTerminal(ctx context.Context, id uuid.UUID) (resource.Resource, error) {
	res, err := t.repo.Get(ctx, id)
	if err != nil {
		return resource.Resource{}, err
	}
	if Terminal(res.Status.Phase) {
		return resource.Resource{}, ErrAlreadyTerminal
	}
	return res, nil
}

// MarkRunning transitions an Operation to PhaseRunning with an optional
// progress percentage.
func (t *Tracker) MarkRunning(ctx context.Context, id uuid.UUID, expectedVersion int64, progressPercent int) (resource.Resource, error) {
	if _, err := t.checkNotTerminal(ctx, id); err != nil {
		return resource.Resource{}, err
	}
	return t.transition(ctx, id, expectedVersion, PhaseRunning, StatusExtra{ProgressPercent: progressPercent})
}

// Complete transitions an Operation to PhaseSucceeded with its result.
func (t *Tracker) Complete(ctx context.Context, id uuid.UUID, expectedVersion int64, result json.RawMessage) (resource.Resource, error) {
	if _, err := t.checkNotTerminal(ctx, id); err != nil {
		return resource.Resource{}, err
	}
	return t.transition(ctx, id, expectedVersion, PhaseSucceeded, StatusExtra{ProgressPercent: 100, Result: result})
}

// Fail transitions an Operation to PhaseFailed with the error that caused it.
func (t *Tracker) Fail(ctx context.Context, id uuid.UUID, expectedVersion int64, resultErr error) (resource.Resource, error) {
	if _, err := t.checkNotTerminal(ctx, id); err != nil {
		return resource.Resource{}, err
	}
	msg := ""
	if resultErr != nil {
		msg = resultErr.Error()
	}
	return t.transition(ctx, id, expectedVersion, PhaseFailed, StatusExtra{ErrorMessage: msg})
}

// Cancel transitions an Operation to PhaseCancelled. Returns ErrAlreadyTerminal
// if the Operation has already reached a terminal phase — cancellability
// against a non-cancellable Operation's Spec.Cancellable is checked by the
// caller (cpactions.CancelOperation), since that maps to a distinct API
// error (422 ACTION_NOT_CANCELLABLE) rather than this package's own error.
func (t *Tracker) Cancel(ctx context.Context, id uuid.UUID, expectedVersion int64) (resource.Resource, error) {
	if _, err := t.checkNotTerminal(ctx, id); err != nil {
		return resource.Resource{}, err
	}
	return t.transition(ctx, id, expectedVersion, PhaseCancelled, StatusExtra{})
}

// Get retrieves an Operation by ID. This is a Query (Control Plane Spec §4:
// "GetOperation(operationId) — a Query, read-only, no side effects"), so
// httpapi calls this directly rather than routing GetOperation through
// dispatcher.Dispatcher — no audit record, no policy check.
func (t *Tracker) Get(ctx context.Context, id uuid.UUID) (resource.Resource, error) {
	res, err := t.repo.Get(ctx, id)
	if err != nil {
		return resource.Resource{}, err
	}
	if res.Metadata.Kind != Kind {
		return resource.Resource{}, resource.ErrNotFound
	}
	return res, nil
}
