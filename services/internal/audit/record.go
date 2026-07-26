// Package audit implements the Audit Log (Control Plane Spec §1, §6, D-019):
// the permanent, append-only record of every Platform Action invocation
// attempt.
//
// Deliberately not a Resource kind: an audit record has no spec/status
// split, no optimistic-concurrency need (it is never updated), no RBAC scope
// of its own (nothing ever invokes an Action on an audit record), and no
// meaningful Name. Forcing it through the generic envelope would drag in
// CAS/versioning machinery designed for mutable infrastructure state, and
// would make audit rows accidentally visible/mutable via the generic
// GET/List/POST .../actions/... routes — the opposite of "permanent,
// append-only" (D-019). Control Plane Spec §7 already anticipates this ("does
// not pick a technology for the Audit Log... those are Relational OLTP
// Database contract instances") — a dedicated table is within what the
// frozen spec already contemplated, not a new architectural decision.
package audit

import (
	"time"

	"github.com/google/uuid"
)

// Decision mirrors policy.Decision.Allowed as a persisted value, without this
// package importing policy (audit has no business knowing RBAC internals,
// only the outcome).
type Decision string

const (
	DecisionAllow Decision = "allow"
	DecisionDeny  Decision = "deny"
)

// Record is one append-only audit entry, linking (Control Plane Spec §6):
// "actionId, actionType + version, caller identity (userId or aiAgentId),
// target resourceId(s), timestamp, Policy Engine decision (allow/deny + which
// rule matched), and — if long-running — the operationId it produced."
type Record struct {
	AuditID           uuid.UUID
	ActionID          uuid.UUID // == correlationId in the API error envelope (API Standards §3)
	ActionType        string
	ActionVersion     int
	CallerUserID      *uuid.UUID
	CallerAIAgentID   *uuid.UUID
	OrganizationID    uuid.UUID
	TargetResourceIDs []uuid.UUID
	Decision          Decision
	MatchedRule       string
	OperationID       *uuid.UUID // set iff long-running
	ErrorCode         string     // "" if the invocation succeeded
	Timestamp         time.Time
}
