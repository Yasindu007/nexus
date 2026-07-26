// Package idempotency implements API Standards §5's Idempotency-Key
// contract: "If a request with the same key is received again within the
// retention window, the platform returns the original response rather than
// re-executing." It is kept out of internal/dispatcher (which stays free of
// HTTP-envelope concerns) and used only by internal/httpapi, wrapping the
// dispatch call.
//
// No TTL/GC is implemented in Step 2 — deliberately not over-engineered for
// Vertical Slice volume; log-implementation-note candidate before real load.
package idempotency

import (
	"context"

	"github.com/google/uuid"
)

// Store looks up and records (key, actionType, callerSubjectID,
// organizationID, targetResourceID) -> (statusCode, response body) pairs.
// key is the client-supplied Idempotency-Key header value.
//
// callerSubjectID and organizationID are part of the lookup/store key, not
// incidental fields: an Idempotency-Key is a client-supplied string, so
// without scoping by caller, one caller reusing (or guessing/observing)
// another caller's key for the same actionType would replay that other
// caller's stored response verbatim — including resource data — with zero
// policy re-evaluation for the actual current caller. Scoping by caller
// alone still isn't enough, since the same caller may hold RoleAssignments
// in multiple Organizations — without organizationID too, that caller could
// get back a stale response captured in a different Organization for the
// same key+actionType, skipping policy evaluation for the real request's
// actual Organization (security-review finding, Control Plane step).
//
// targetResourceID closes a further gap in the same family: a caller can
// hold a Resource-scope RoleAssignment restricted to one specific resource
// (policy.matchScope's ScopeResource), with no organization-wide grant. Key
// + actionType + caller + org alone can't distinguish "cancel Operation A"
// from "cancel Operation B" — reusing the same key against a different
// resource the caller has no grant on would replay A's cached success for
// B, with policy.Engine.Evaluate never invoked for the real request
// (security-review finding, Control Plane step). uuid.Nil means "no target"
// (creation-style actions), matching
// dispatcher.InvokeRequest.TargetResourceID's convention.
type Store interface {
	Lookup(ctx context.Context, key, actionType string, callerSubjectID, organizationID, targetResourceID uuid.UUID) (statusCode int, body []byte, found bool, err error)
	Store(ctx context.Context, key, actionType string, callerSubjectID, organizationID, targetResourceID uuid.UUID, statusCode int, body []byte) error
}
