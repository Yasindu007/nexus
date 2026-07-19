package identity

import (
	"context"
	"fmt"
	"net/http"

	"github.com/google/uuid"
)

// Debug headers InsecureDevResolver reads caller identity from. Exactly one
// of the two must be present and parse as a UUID.
const (
	DebugUserIDHeader    = "X-Nexus-Debug-User-Id"
	DebugAIAgentIDHeader = "X-Nexus-Debug-Ai-Agent-Id"
)

// InsecureDevResolver resolves caller identity from an unsigned
// X-Nexus-Debug-User-Id / X-Nexus-Debug-Ai-Agent-Id request header — ZERO
// verification of any kind. It exists only to develop and exercise the
// Vertical Slice before D-017's real WSO2-backed Resolver exists.
//
// SECURITY: this is a deliberate, temporary authentication bypass. Anyone
// who can reach an endpoint wired to this Resolver can claim to be any user
// or AI agent simply by setting a header. cmd/controlplane/main.go must only
// construct this behind an explicit NEXUS_INSECURE_DEV_AUTH=true opt-in, and
// must refuse to start otherwise — see main.go's startup check. Flagged for
// the mandatory security-review pass on this step (Control Plane is the
// authZ boundary) and via log-implementation-note: this resolver must be
// replaced before any non-development deployment.
type InsecureDevResolver struct{}

var _ Resolver = InsecureDevResolver{}

func (InsecureDevResolver) Resolve(ctx context.Context, r *http.Request) (Identity, error) {
	if v := r.Header.Get(DebugAIAgentIDHeader); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			return Identity{}, fmt.Errorf("%w: invalid %s: %v", ErrUnauthenticated, DebugAIAgentIDHeader, err)
		}
		return Identity{AIAgentID: &id}, nil
	}
	if v := r.Header.Get(DebugUserIDHeader); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			return Identity{}, fmt.Errorf("%w: invalid %s: %v", ErrUnauthenticated, DebugUserIDHeader, err)
		}
		return Identity{UserID: &id}, nil
	}
	return Identity{}, fmt.Errorf("%w: no %s or %s header present", ErrUnauthenticated, DebugUserIDHeader, DebugAIAgentIDHeader)
}
