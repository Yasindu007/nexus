// Package reconcile holds Resource Manager's concrete reconcile.Reconciler
// implementations. Separate from internal/resourcemanager itself so the
// generic action-handler package doesn't need to import reconciliation
// machinery it never calls directly (Loop.Run is wired independently in
// cmd/controlplane/main.go).
package reconcile

import (
	"context"
	"time"

	"github.com/nexus-cloud-platform/nexus/internal/reconcile"
	"github.com/nexus-cloud-platform/nexus/internal/resource"
)

// reconcilingConditionType is the Condition.Type stubDatabaseReconciler
// sets/clears each cycle — mirrors the Kubernetes convention of a
// persistent condition Type whose Status flips True/False rather than the
// condition appearing/disappearing.
const reconcilingConditionType = "Reconciling"

// stubDatabaseReconciler is Step 5's one deliberately-honest no-op
// Reconciler, registered for Database Resources. It proves the
// reconciliation loop's mechanism (Observe/Diff/Plan/Apply/Verify/
// UpdateStatus call order, driftStatus persistence) end-to-end against
// real Database Resources without inventing Provider-resolution machinery
// ahead of Steps 8-9 — no Deployment/Capability Provider exists yet to
// really observe live state against, so there is nothing genuine to diff,
// plan, or apply. Observe treats the Resource's own Spec as if it were the
// observed state (the only state available); Diff/Plan/Apply/Verify are
// no-ops, since a spec compared against itself never has anything to
// reconcile.
type stubDatabaseReconciler struct{}

// NewStubDatabaseReconciler returns Step 5's stub Database Reconciler.
func NewStubDatabaseReconciler() reconcile.Reconciler {
	return stubDatabaseReconciler{}
}

func (stubDatabaseReconciler) Observe(_ context.Context, res resource.Resource) (reconcile.ObservedState, error) {
	return res.Spec, nil
}

func (stubDatabaseReconciler) Diff(context.Context, resource.Resource, reconcile.ObservedState) (reconcile.Diff, error) {
	return nil, nil
}

func (stubDatabaseReconciler) Plan(context.Context, resource.Resource, reconcile.Diff) (reconcile.Plan, error) {
	return nil, nil
}

func (stubDatabaseReconciler) Apply(context.Context, resource.Resource, reconcile.Plan) (reconcile.ApplyResult, error) {
	return nil, nil
}

func (stubDatabaseReconciler) Verify(context.Context, resource.Resource, reconcile.ApplyResult) (reconcile.VerifyResult, error) {
	return nil, nil
}

// UpdateStatus sets driftStatus: in-sync on a clean cycle (every cycle,
// today — this stub's own stages never return an error). On a failed cycle
// (stepErr != nil), it sets driftStatus: unknown and a True Reconciling
// condition instead — RESOURCE_MANAGER.md §11's documented failure mode
// for "Provider unreachable during reconciliation" — rather than silently
// leaving the prior driftStatus stale and unexplained. This branch is
// unreachable in Step 5 (nothing above can fail yet) but is real,
// unit-tested code a future non-stub Database Reconciler inherits as-is.
func (stubDatabaseReconciler) UpdateStatus(_ context.Context, res resource.Resource, _ reconcile.VerifyResult, stepErr error) (resource.Status, error) {
	status := res.Status
	now := time.Now().UTC()

	if stepErr != nil {
		status.DriftStatus = resource.DriftStatusUnknown
		status.Conditions = setCondition(status.Conditions, resource.Condition{
			Type: reconcilingConditionType, Status: resource.ConditionTrue,
			Reason: "ReconciliationFailed", Message: stepErr.Error(), LastTransitionTime: now,
		})
		return status, nil
	}

	status.DriftStatus = resource.DriftStatusInSync
	status.Conditions = setCondition(status.Conditions, resource.Condition{
		Type: reconcilingConditionType, Status: resource.ConditionFalse,
		Reason: "InSync", Message: "reconciliation cycle completed cleanly", LastTransitionTime: now,
	})
	return status, nil
}

// setCondition replaces the existing Condition of the same Type, or
// appends c if none exists — keeps at most one Condition per Type rather
// than growing unbounded across repeated reconciliation passes.
func setCondition(conditions []resource.Condition, c resource.Condition) []resource.Condition {
	for i, existing := range conditions {
		if existing.Type == c.Type {
			conditions[i] = c
			return conditions
		}
	}
	return append(conditions, c)
}
