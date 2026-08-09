package policy

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/nexus-cloud-platform/nexus/internal/action"
	"github.com/nexus-cloud-platform/nexus/internal/identity"
	"github.com/nexus-cloud-platform/nexus/internal/resource/resourcetest"
)

func humanCaller() identity.Identity {
	id := uuid.New()
	return identity.Identity{UserID: &id}
}

func aiCaller() identity.Identity {
	id := uuid.New()
	return identity.Identity{AIAgentID: &id}
}

func lowRiskMutatingDef() action.Definition {
	return action.Definition{ActionType: "CreateProject", RiskTier: action.RiskTierLow, AIPolicy: action.AIPolicyAutoAllowed}
}

func queryDef() action.Definition {
	return action.Definition{ActionType: "GetApplicationStatus", RiskTier: action.RiskTierLow, AIPolicy: action.AIPolicyAutoAllowed, IsQuery: true}
}

func TestEngine_Bootstrap_CreateOrganization(t *testing.T) {
	engine := NewEngine(resourcetest.New())
	def := action.Definition{ActionType: "CreateOrganization"}
	ctx := context.Background()

	d, err := engine.Evaluate(ctx, humanCaller(), def, uuid.Nil, uuid.Nil)
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if !d.Allowed {
		t.Fatalf("human CreateOrganization: got denied, want allowed (reason: %s)", d.Reason)
	}

	d, err = engine.Evaluate(ctx, aiCaller(), def, uuid.Nil, uuid.Nil)
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if d.Allowed {
		t.Fatal("AI CreateOrganization: got allowed, want denied")
	}
}

func TestEngine_OrganizationScopeGrant(t *testing.T) {
	repo := resourcetest.New()
	engine := NewEngine(repo)
	ctx := context.Background()

	caller := humanCaller()
	orgID := uuid.New()
	if _, err := GrantRoleAssignment(ctx, repo, orgID, caller, RoleOrganizationOwner, ScopeOrganization, orgID); err != nil {
		t.Fatalf("GrantRoleAssignment: %v", err)
	}

	d, err := engine.Evaluate(ctx, caller, lowRiskMutatingDef(), orgID, uuid.Nil)
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if !d.Allowed {
		t.Fatalf("expected allowed, got denied: %s", d.Reason)
	}
}

func TestEngine_NoGrant_Denied(t *testing.T) {
	repo := resourcetest.New()
	engine := NewEngine(repo)
	ctx := context.Background()

	d, err := engine.Evaluate(ctx, humanCaller(), lowRiskMutatingDef(), uuid.New(), uuid.Nil)
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if d.Allowed {
		t.Fatal("expected denied with no RoleAssignment")
	}
}

func TestEngine_ResourceScopeBeatsOrganizationScope(t *testing.T) {
	repo := resourcetest.New()
	engine := NewEngine(repo)
	ctx := context.Background()

	orgID := uuid.New()
	targetResourceID := uuid.New()
	viewer := humanCaller()

	// Viewer at Organization scope (cannot invoke a mutating action)...
	if _, err := GrantRoleAssignment(ctx, repo, orgID, viewer, RoleViewer, ScopeOrganization, orgID); err != nil {
		t.Fatalf("GrantRoleAssignment (org): %v", err)
	}
	// ...but Contributor at the specific Resource's scope (can).
	if _, err := GrantRoleAssignment(ctx, repo, orgID, viewer, RoleContributor, ScopeResource, targetResourceID); err != nil {
		t.Fatalf("GrantRoleAssignment (resource): %v", err)
	}

	d, err := engine.Evaluate(ctx, viewer, lowRiskMutatingDef(), orgID, targetResourceID)
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if !d.Allowed {
		t.Fatalf("expected Resource-scope grant to allow, got denied: %s", d.Reason)
	}
}

// TestEngine_ResourceScopeDenyIsAuthoritative is the regression test for the
// mirror image of TestEngine_ResourceScopeBeatsOrganizationScope, and the
// CodeRabbit-flagged RBAC scope-fallback bug: a Resource-scope grant that
// exists but doesn't cover the invoked action (Viewer, denied for a
// mutation) must be the final word — it must NOT fall through to a broader
// Organization-scope grant that would have allowed the mutation. Before the
// fix, matchScope's ok=false (returned whenever no *granting* assignment was
// found, conflating "no assignment at this scope" with "an assignment
// exists but doesn't grant this action") let Evaluate fall through to the
// Organization scope and incorrectly allow.
func TestEngine_ResourceScopeDenyIsAuthoritative(t *testing.T) {
	repo := resourcetest.New()
	engine := NewEngine(repo)
	ctx := context.Background()

	orgID := uuid.New()
	targetResourceID := uuid.New()
	caller := humanCaller()

	// OrganizationOwner at Organization scope (would allow the mutation on
	// its own)...
	if _, err := GrantRoleAssignment(ctx, repo, orgID, caller, RoleOrganizationOwner, ScopeOrganization, orgID); err != nil {
		t.Fatalf("GrantRoleAssignment (org): %v", err)
	}
	// ...but Viewer at the specific Resource's scope (cannot invoke a
	// mutating action) -- the more specific grant must win, denying.
	if _, err := GrantRoleAssignment(ctx, repo, orgID, caller, RoleViewer, ScopeResource, targetResourceID); err != nil {
		t.Fatalf("GrantRoleAssignment (resource): %v", err)
	}

	d, err := engine.Evaluate(ctx, caller, lowRiskMutatingDef(), orgID, targetResourceID)
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if d.Allowed {
		t.Fatal("expected the Resource-scope Viewer grant to authoritatively deny, but the broader Organization-scope grant allowed it")
	}

	// The same caller invoking a query action against the same resource
	// must still succeed -- the fix must not turn a matched Resource scope
	// into a blanket deny, only an authoritative one for what it actually
	// decides.
	d, err = engine.Evaluate(ctx, caller, queryDef(), orgID, targetResourceID)
	if err != nil {
		t.Fatalf("Evaluate (query): %v", err)
	}
	if !d.Allowed {
		t.Fatalf("expected Viewer to be allowed to query, got denied: %s", d.Reason)
	}
}

func TestEngine_Viewer_CannotMutate_CanQuery(t *testing.T) {
	repo := resourcetest.New()
	engine := NewEngine(repo)
	ctx := context.Background()

	orgID := uuid.New()
	viewer := humanCaller()
	if _, err := GrantRoleAssignment(ctx, repo, orgID, viewer, RoleViewer, ScopeOrganization, orgID); err != nil {
		t.Fatalf("GrantRoleAssignment: %v", err)
	}

	d, err := engine.Evaluate(ctx, viewer, lowRiskMutatingDef(), orgID, uuid.Nil)
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if d.Allowed {
		t.Fatal("Viewer should not be able to invoke a mutating action")
	}

	d, err = engine.Evaluate(ctx, viewer, queryDef(), orgID, uuid.Nil)
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if !d.Allowed {
		t.Fatalf("Viewer should be able to invoke a query action, got denied: %s", d.Reason)
	}
}

func TestEngine_GateAI_NonLowRiskDenied(t *testing.T) {
	repo := resourcetest.New()
	engine := NewEngine(repo)
	ctx := context.Background()

	orgID := uuid.New()
	ai := aiCaller()
	if _, err := GrantRoleAssignment(ctx, repo, orgID, ai, RoleOrganizationOwner, ScopeOrganization, orgID); err != nil {
		t.Fatalf("GrantRoleAssignment: %v", err)
	}

	mediumDef := action.Definition{ActionType: "SomeMediumAction", RiskTier: action.RiskTierMedium, AIPolicy: action.AIPolicyApprovalRequired}
	d, err := engine.Evaluate(ctx, ai, mediumDef, orgID, uuid.Nil)
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if d.Allowed {
		t.Fatal("AI caller should be denied for a non-Low-risk action even with an OrganizationOwner grant")
	}
}

func TestEngine_GateAI_LowRiskAllowed(t *testing.T) {
	repo := resourcetest.New()
	engine := NewEngine(repo)
	ctx := context.Background()

	orgID := uuid.New()
	ai := aiCaller()
	if _, err := GrantRoleAssignment(ctx, repo, orgID, ai, RoleOrganizationOwner, ScopeOrganization, orgID); err != nil {
		t.Fatalf("GrantRoleAssignment: %v", err)
	}

	d, err := engine.Evaluate(ctx, ai, lowRiskMutatingDef(), orgID, uuid.Nil)
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if !d.Allowed {
		t.Fatalf("AI caller with a valid grant should be allowed for a Low-risk auto-allowed action, got denied: %s", d.Reason)
	}
}

func TestGrantRoleAssignment_Idempotent(t *testing.T) {
	repo := resourcetest.New()
	ctx := context.Background()
	orgID := uuid.New()
	caller := humanCaller()

	first, err := GrantRoleAssignment(ctx, repo, orgID, caller, RoleOrganizationOwner, ScopeOrganization, orgID)
	if err != nil {
		t.Fatalf("first GrantRoleAssignment: %v", err)
	}
	second, err := GrantRoleAssignment(ctx, repo, orgID, caller, RoleOrganizationOwner, ScopeOrganization, orgID)
	if err != nil {
		t.Fatalf("second GrantRoleAssignment: %v", err)
	}
	if first.Metadata.ResourceID != second.Metadata.ResourceID {
		t.Fatalf("expected idempotent grant to return the same RoleAssignment, got %s and %s",
			first.Metadata.ResourceID, second.Metadata.ResourceID)
	}
}
