package policy

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/nexus-cloud-platform/nexus/internal/action"
	"github.com/nexus-cloud-platform/nexus/internal/identity"
	"github.com/nexus-cloud-platform/nexus/internal/resource"
)

// assignmentsForCaller lists every non-deleted RoleAssignment in
// organizationID whose subject matches caller. RoleAssignment is scoped to
// a single Organization (its own OrganizationID), so this List call never
// needs to cross an Organization boundary — consistent with D-016's "Permission
// resolution never has to cross an Organization boundary."
func (e *Engine) assignmentsForCaller(ctx context.Context, caller identity.Identity, organizationID uuid.UUID) ([]RoleAssignmentSpec, error) {
	subject := caller.SubjectID()
	var specs []RoleAssignmentSpec
	cursor := ""

	// Follows every page rather than reading only the first 500 rows — a
	// single-page read would silently make RoleAssignments past the first
	// page invisible to Evaluate for every caller in an Organization that
	// size, producing an incorrect deny with no error or log signal
	// (security/correctness finding, Control Plane step).
	for {
		result, err := e.repo.List(ctx, resource.ListOptions{
			OrganizationID: organizationID,
			Kind:           Kind,
			PageSize:       500,
			Cursor:         cursor,
		})
		if err != nil {
			return nil, fmt.Errorf("list role assignments: %w", err)
		}

		for _, res := range result.Items {
			spec, err := resource.DecodeSpec[RoleAssignmentSpec](res)
			if err != nil {
				return nil, fmt.Errorf("decode role assignment %s: %w", res.Metadata.ResourceID, err)
			}
			if caller.IsAI() {
				if spec.SubjectAIAgentID != nil && *spec.SubjectAIAgentID == subject {
					specs = append(specs, spec)
				}
				continue
			}
			if spec.SubjectUserID != nil && *spec.SubjectUserID == subject {
				specs = append(specs, spec)
			}
		}

		if result.NextCursor == "" {
			break
		}
		cursor = result.NextCursor
	}
	return specs, nil
}

// matchScope looks at every assignment granting scopeType/scopeResourceID
// (there may be more than one). matched reports whether at least one such
// assignment exists, regardless of whether any of them actually grants def —
// the caller (Evaluate) must treat matched=true as authoritative and not
// fall through to a broader scope, even when the returned Decision denies
// (Core Resource Model §7: "applies the most specific explicit grant
// found... broader scopes don't override a more specific grant" — a
// matched-but-insufficient scope is still the most specific grant found).
// matched=false means no assignment exists at this exact scope at all, the
// only case where falling through to a broader scope is correct.
func matchScope(assignments []RoleAssignmentSpec, scopeType ScopeType, scopeResourceID uuid.UUID, def action.Definition) (decision Decision, matched bool) {
	var lastRole RoleName
	for _, a := range assignments {
		if a.ScopeType != scopeType || a.ScopeResourceID != scopeResourceID {
			continue
		}
		matched = true
		if roleCanInvoke(a.Role, def) {
			return Decision{
				Allowed:     true,
				MatchedRule: fmt.Sprintf("RoleAssignment(role=%s, scope=%s:%s)", a.Role, scopeType, scopeResourceID),
			}, true
		}
		lastRole = a.Role
	}
	if matched {
		return Decision{
			Allowed: false,
			Reason:  fmt.Sprintf("RoleAssignment(role=%s, scope=%s:%s) does not grant this action", lastRole, scopeType, scopeResourceID),
		}, true
	}
	return Decision{}, false
}

// roleCanInvoke reports whether role may invoke def. A read-only
// (Definition.IsQuery) action may be invoked by any role, including Viewer;
// a mutating action requires a role in mutateCapable.
func roleCanInvoke(role RoleName, def action.Definition) bool {
	if def.IsQuery {
		return true
	}
	return mutateCapable[role]
}
