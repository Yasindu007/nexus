// Package identity models the caller-identity abstraction the Policy Engine
// and Dispatcher evaluate against. It is written entirely against a stable
// internal userId/aiAgentId, per D-017's explicit requirement: "RBAC and
// Resource ownership reference identity via a stable internal user/org ID,
// never coupling directly to WSO2-specific identifiers." Nothing in this
// package or its callers knows about WSO2, OIDC, or SAML — Resolver is the
// seam a real Identity Provider integration (D-017) drops in behind, once
// one exists.
package identity

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"
)

// ErrUnauthenticated indicates a Resolver could not resolve any caller
// identity from the request.
var ErrUnauthenticated = errors.New("identity: unauthenticated")

// Identity is a resolved caller: either a human User or an AI Agent (D-012,
// D-017), never both. Exactly one of UserID/AIAgentID is set.
type Identity struct {
	UserID    *uuid.UUID
	AIAgentID *uuid.UUID
}

// IsAI reports whether this Identity represents an AI Agent rather than a
// human User — the distinction the Policy Engine's D-012 gate needs.
func (i Identity) IsAI() bool {
	return i.AIAgentID != nil
}

// SubjectID returns whichever ID is set — the value used as CreatedBy/
// OwnerID/audit-record caller fields, and as the RoleAssignment subject.
func (i Identity) SubjectID() uuid.UUID {
	if i.AIAgentID != nil {
		return *i.AIAgentID
	}
	if i.UserID != nil {
		return *i.UserID
	}
	return uuid.Nil
}

// Resolver resolves the caller identity for an inbound HTTP request. Callers
// (httpapi's middleware) never see how identity was actually resolved — that
// stays behind this interface. The Vertical Slice's InsecureDevResolver is
// today's only implementation; a real D-017-backed resolver (Bearer token ->
// Identity Provider -> internal userId/aiAgentId) replaces it wholesale, with
// no change to any call site.
type Resolver interface {
	Resolve(ctx context.Context, r *http.Request) (Identity, error)
}
