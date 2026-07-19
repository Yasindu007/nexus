// Package cpactions holds the Platform Actions the Control Plane owns
// permanently — unlike internal/vslice's handlers, these have no future
// owning service to hand off to (Blueprint: Platform Control Plane "Owns:
// ... Platform Action definitions ... Operation records").
//
// ListActions and DescribeAction (API Standards §1's control-plane-level GET
// endpoints) are deliberately NOT registered Platform Actions here: they
// return a list/single Action Definition, not a Resource, so they don't fit
// action.Handler's Resource-shaped return contract — like GetOperation, they
// are direct httpapi routes reading straight from the action.Registry, never
// going through the Dispatcher (no audit record, no policy check, consistent
// with them being Queries per API Standards' GET verb). This package
// therefore holds only CancelOperation, the one control-plane-native action
// that actually mutates state.
package cpactions

import (
	"context"
	"fmt"

	"github.com/nexus-cloud-platform/nexus/internal/action"
	"github.com/nexus-cloud-platform/nexus/internal/operation"
	"github.com/nexus-cloud-platform/nexus/internal/resource"
)

// RegisterAll registers every Control-Plane-native Platform Action.
func RegisterAll(reg *action.Registry, ops *operation.Tracker) error {
	return reg.Register(action.Definition{
		ActionType:    "CancelOperation",
		Version:       1,
		TargetKinds:   []resource.Kind{operation.Kind},
		RiskTier:      action.RiskTierLow,
		AIPolicy:      action.AIPolicyAutoAllowed,
		IsLongRunning: false,
		IsCancellable: false,
		IsQuery:       false,
		Handler:       cancelOperationHandler(ops),
	})
}

// cancelOperationHandler cancels the Operation identified by
// inv.TargetResourceID. Control Plane Spec §4: "Not every Operation is
// cancellable mid-flight (a Definition declares isCancellable); attempting
// to cancel a non-cancellable Operation is a rejected Action, not a silent
// no-op" — checked here against the target Operation's own Spec.Cancellable
// (distinct from this Definition's own IsCancellable field, which describes
// whether CancelOperation itself can be cancelled — it can't).
func cancelOperationHandler(ops *operation.Tracker) action.Handler {
	return func(ctx context.Context, inv action.Invocation) (action.HandlerResult, error) {
		current, err := ops.Get(ctx, inv.TargetResourceID)
		if err != nil {
			return action.HandlerResult{}, err
		}

		spec, err := resource.DecodeSpec[operation.Spec](current)
		if err != nil {
			return action.HandlerResult{}, fmt.Errorf("decode operation spec: %w", err)
		}
		if !spec.Cancellable {
			return action.HandlerResult{}, operation.ErrNotCancellable
		}

		updated, err := ops.Cancel(ctx, inv.TargetResourceID, inv.ExpectedVersion)
		if err != nil {
			return action.HandlerResult{}, err
		}
		return action.HandlerResult{Resource: updated}, nil
	}
}
