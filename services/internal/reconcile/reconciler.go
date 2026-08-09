// Package reconcile implements the kind-agnostic reconciliation contract
// RESOURCE_MANAGER.md §9 describes: Observe -> Diff -> Plan -> Apply ->
// Verify -> UpdateStatus, orchestrated by Loop, executed per-kind by
// whatever Reconciler a caller registers.
//
// This package deliberately knows nothing about any specific kind
// (Database, Application, ...) or Provider — it lives outside
// internal/resourcemanager so Deployment Engine (Step 8) can implement
// Reconciler for Application and Database without importing Resource
// Manager's action-handler code. No concrete Reconciler is registered
// anywhere yet as of Step 5: Database's Reconciler is explicitly owned by
// Workloads/Deployment Engine (RESOURCE_MANAGER.md §9), not Resource
// Manager, so cmd/controlplane/main.go wires an empty Registry into Loop
// for now — a real mechanism with nothing plugged into it yet.
package reconcile

import (
	"context"

	"github.com/nexus-cloud-platform/nexus/internal/resource"
)

// ObservedState is a Reconciler-opaque snapshot of a Resource's live
// infrastructure state, as read by Observe. Diff, Plan, ApplyResult, and
// VerifyResult are the same kind of opaque payload for their respective
// stages — this package never interprets any of them; each Reconciler
// defines its own concrete types and asserts internally, the same way
// resource.Resource.Spec stays opaque json.RawMessage until a caller that
// knows its kind calls resource.DecodeSpec.
type ObservedState any
type Diff any
type Plan any
type ApplyResult any
type VerifyResult any

// Reconciler implements one Resource kind's reconciliation cycle
// (RESOURCE_MANAGER.md §9).
type Reconciler interface {
	Observe(ctx context.Context, res resource.Resource) (ObservedState, error)
	Diff(ctx context.Context, res resource.Resource, observed ObservedState) (Diff, error)
	Plan(ctx context.Context, res resource.Resource, diff Diff) (Plan, error)
	Apply(ctx context.Context, res resource.Resource, plan Plan) (ApplyResult, error)
	Verify(ctx context.Context, res resource.Resource, applied ApplyResult) (VerifyResult, error)

	// UpdateStatus computes the Status to persist after one reconciliation
	// cycle. Loop always calls this, even when an earlier stage failed
	// (stepErr non-nil, verified the zero value in that case) —
	// RESOURCE_MANAGER.md §11's failure-mode table requires a Provider
	// outage to still update status (driftStatus -> unknown, a Reconciling
	// condition), so a Reconciler can't silently skip status reporting by
	// erroring early.
	UpdateStatus(ctx context.Context, res resource.Resource, verified VerifyResult, stepErr error) (resource.Status, error)
}
