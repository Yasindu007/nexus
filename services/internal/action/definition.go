// Package action defines what a Platform Action is (Control Plane Spec §2):
// a Definition (actionType, target kinds, input schema, risk tier, whether
// it's long-running/cancellable/a query) plus the Handler that executes it.
//
// This package defines what an Action IS, not what any specific Action DOES
// — see internal/vslice and internal/cpactions for handler implementations.
// It knows nothing about RBAC, audit, or Operations; those are
// internal/policy, internal/audit, and internal/operation's jobs — this
// package only models the invocable-action catalog dispatcher.Dispatcher
// consumes.
package action

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"

	"github.com/nexus-cloud-platform/nexus/internal/identity"
	"github.com/nexus-cloud-platform/nexus/internal/resource"
)

// RiskTier is a Platform Action's declared risk classification (D-012).
type RiskTier string

const (
	RiskTierLow          RiskTier = "Low"
	RiskTierMedium       RiskTier = "Medium"
	RiskTierHighCritical RiskTier = "High-Critical"
)

// AIPolicy is a Platform Action's declared AI-execution policy (D-012).
type AIPolicy string

const (
	AIPolicyAutoAllowed      AIPolicy = "auto-allowed"
	AIPolicyApprovalRequired AIPolicy = "approval-required"
	AIPolicyRestricted       AIPolicy = "restricted"
)

// InputValidator validates an invocation's raw input against a Definition's
// declared schema (Control Plane Spec §2.1). A typed Go struct with a
// Validate method (mirroring resource.CreateInput's own convention) is
// sufficient for the Vertical Slice's actions; formal JSON Schema is not
// needed yet.
type InputValidator interface {
	Validate(raw json.RawMessage) error
}

// Invocation is the fully-resolved context a Handler executes with. The
// Dispatcher builds one per invocation after the Policy Engine has already
// allowed it — a Handler never re-checks policy itself.
type Invocation struct {
	ActionID         uuid.UUID
	Caller           identity.Identity
	OrganizationID   uuid.UUID
	TargetResourceID uuid.UUID // uuid.Nil for creation-style actions
	ExpectedVersion  int64     // 0 == If-Match not supplied
	OperationID      *uuid.UUID
	Input            json.RawMessage
}

// OperationOutcome tells the Dispatcher that a long-running Handler's work is
// already done by the time Handler returns, so the Operation it created
// should be completed immediately rather than left Running. Every Step 2
// long-running Handler is (fake-)synchronous in this sense — a genuinely
// async Handler that leaves the Operation Running and completes it
// out-of-band is not needed until a real owning service (e.g. Deployment
// Engine, Step 8) exists, and would simply return a nil OperationOutcome.
type OperationOutcome struct {
	Succeeded bool
	Result    json.RawMessage
}

// HandlerResult is what a Handler returns on success.
type HandlerResult struct {
	Resource         resource.Resource
	OperationOutcome *OperationOutcome
}

// Handler executes a single Action invocation. It never performs its own
// policy check (the Dispatcher already resolved that) and never writes an
// audit record (the Dispatcher does that too) — a Handler's only job is the
// domain-specific work.
type Handler func(ctx context.Context, inv Invocation) (HandlerResult, error)

// Definition is a registered Platform Action (Control Plane Spec §2.1):
// "actionType, target Resource kind(s), input schema, risk tier, and
// isLongRunning" plus isCancellable/isQuery.
type Definition struct {
	ActionType string
	// Version starts at 1 for every Step 2 action. A distinct version gets
	// its own actionType string (e.g. "DeployApplication.v2", API Standards
	// §8 / Control Plane Spec §5) rather than a second lookup axis on
	// Catalog; Step 2 has no action with more than one version.
	Version int

	TargetKinds []resource.Kind
	InputSchema InputValidator

	RiskTier RiskTier
	AIPolicy AIPolicy

	IsLongRunning bool
	IsCancellable bool
	// IsQuery marks a read-only action (no side effects, per the Blueprint's
	// service communication rules) — lets a Viewer-scoped RoleAssignment
	// invoke it where a mutating action would be denied.
	IsQuery bool

	Handler Handler
}
