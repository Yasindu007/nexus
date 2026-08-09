package policy

import (
	"context"

	"github.com/google/uuid"

	"github.com/nexus-cloud-platform/nexus/internal/action"
	"github.com/nexus-cloud-platform/nexus/internal/identity"
	"github.com/nexus-cloud-platform/nexus/internal/resource"
)

// Decision is the result of evaluating whether a caller may invoke an
// Action. MatchedRule/Reason both feed the Audit Log record (Control Plane
// Spec §6: "Policy Engine decision (allow/deny + which rule matched)").
type Decision struct {
	Allowed     bool
	MatchedRule string // set when Allowed
	Reason      string // set when !Allowed
}

// Engine is the Policy Engine: it resolves RBAC (Core Resource Model §7) and
// the D-012 AI-execution gate for every invocation.
type Engine struct {
	repo resource.Repository
}

// NewEngine returns an Engine backed by repo (used to read RoleAssignment
// Resources).
func NewEngine(repo resource.Repository) *Engine {
	return &Engine{repo: repo}
}

// bootstrapActionType is the one action exempt from the ordinary RBAC walk —
// see Evaluate's doc comment and the "RBAC bootstrap" section of the Step 2
// plan for why.
const bootstrapActionType = "CreateOrganization"

// Evaluate resolves (caller × role/AI-policy × target Resource scope) ->
// allow/deny (Control Plane Spec §3).
//
// Scope-walk: Core Resource Model §7 specifies a full Resource -> Environment
// -> Project -> Organization walk, applying the most specific explicit grant
// found — broader scopes never override a more specific one, whether that
// specific grant allows or denies (a Resource-scope Viewer assignment must
// not be overridden by a broader OrganizationOwner grant just because the
// Resource-scope one didn't grant this particular action; see matchScope's
// doc comment). Only two levels have real data before Resource Manager
// (Step 5) exists: the specific target Resource, and the Organization — so
// Evaluate checks Resource-scope grants first, and only falls back to
// Organization-scope when no Resource-scope assignment exists at all for
// this target (matchScope's matched=false), never when one exists but
// denies. Team/Project/Environment-scoped RoleAssignments are storable (see
// types.go) but never matched yet; log-implementation-note candidate once
// Resource Manager can supply real parent-chain data.
//
// Bootstrap: CreateOrganization is a single named special case, not a
// generic Definition.SkipPolicyCheck flag (easier to find/audit/remove) —
// any authenticated human caller may invoke it; AI callers are excluded.
// vslice.CreateOrganization grants the caller a bootstrap OrganizationOwner
// RoleAssignment on the new org immediately afterward.
func (e *Engine) Evaluate(ctx context.Context, caller identity.Identity, def action.Definition, organizationID, targetResourceID uuid.UUID) (Decision, error) {
	if def.ActionType == bootstrapActionType {
		if caller.IsAI() {
			return Decision{Allowed: false, Reason: "CreateOrganization requires a human caller"}, nil
		}
		return Decision{Allowed: true, MatchedRule: "bootstrap: CreateOrganization is open to any authenticated human"}, nil
	}

	assignments, err := e.assignmentsForCaller(ctx, caller, organizationID)
	if err != nil {
		return Decision{}, err
	}

	if targetResourceID != uuid.Nil {
		if d, matched := matchScope(assignments, ScopeResource, targetResourceID, def); matched {
			if !d.Allowed {
				// The most specific grant found already decided this —
				// falling through to the broader Organization scope here
				// would let it override a more specific denial, backwards
				// from Core Resource Model §7's rule (code-review finding).
				return d, nil
			}
			return e.gateAI(caller, def, d)
		}
	}
	if d, ok := matchScope(assignments, ScopeOrganization, organizationID, def); ok {
		return e.gateAI(caller, def, d)
	}

	return Decision{Allowed: false, Reason: "no RoleAssignment grants this action at Resource or Organization scope"}, nil
}
