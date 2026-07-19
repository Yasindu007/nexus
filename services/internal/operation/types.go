// Package operation implements the Operation Tracker (Control Plane Spec §4,
// D-021): creating and updating Operations for long-running Platform
// Actions. Operation rides Step 1's generic Resource envelope directly
// (Kind = "Operation", Core Resource Model §3.1's worked example) — no
// schema change to internal/resource/postgres's table was needed, since
// status_phase is plain TEXT and Operation defines its own phase vocabulary
// rather than reusing resource.PhaseActive et al.
package operation

import (
	"encoding/json"

	"github.com/google/uuid"

	"github.com/nexus-cloud-platform/nexus/internal/resource"
)

// Kind is Operation's resource.Kind (D-021).
const Kind resource.Kind = "Operation"

// Phase is Operation's own status.phase vocabulary — deliberately not the
// generic active|suspended|archived|deleted default (Core Resource Model
// §2.3 explicitly allows a kind to define its own; Operation is the
// documented first case).
type Phase = resource.Phase

const (
	PhasePending   Phase = "Pending"
	PhaseRunning   Phase = "Running"
	PhaseSucceeded Phase = "Succeeded"
	PhaseFailed    Phase = "Failed"
	PhaseCancelled Phase = "Cancelled"
	PhaseTimedOut  Phase = "TimedOut"
)

// Terminal reports whether p is one of Operation's terminal phases.
func Terminal(p Phase) bool {
	switch p {
	case PhaseSucceeded, PhaseFailed, PhaseCancelled, PhaseTimedOut:
		return true
	}
	return false
}

// Spec is Operation's Resource.Spec (Core Resource Model §3.1) — set once at
// creation, effectively immutable thereafter.
type Spec struct {
	ActionType        string      `json:"actionType"`
	ActionID          uuid.UUID   `json:"actionId"`
	TargetResourceIDs []uuid.UUID `json:"targetResourceIds"`
	Cancellable       bool        `json:"cancellable"`
}

// StatusExtra is Operation's Resource.Status.StatusExtra.
type StatusExtra struct {
	ProgressPercent int             `json:"progressPercent"`
	Result          json.RawMessage `json:"result,omitempty"`
	// ErrorMessage is set when the Operation ends in PhaseFailed.
	ErrorMessage string `json:"errorMessage,omitempty"`
}
