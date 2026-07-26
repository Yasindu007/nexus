// Package policy implements the Policy Engine (Control Plane Spec §1, §3):
// resolving RBAC (Core Resource Model §7) and AI-execution policy (D-012)
// for every Platform Action invocation.
//
// Role is kept as a small, fixed, in-process enum rather than a persisted
// Resource kind — a literal "Role as a Resource" runs into a bootstrap
// problem, since every resource.CreateInput requires a non-nil
// OrganizationID, but a Role like "OrganizationOwner" is conceptually
// platform-wide and predates any Organization. RoleAssignment (the actual
// tenant-scoped, auditable grant) is a real persisted Resource kind instead —
// it always has a real OrganizationID. Revisit Role-as-enum if tenant-custom
// roles are ever needed (log-implementation-note candidate).
package policy

import "github.com/google/uuid"

// RoleName is one of the fixed built-in roles. Every Vertical Slice action
// is Low risk tier, so this tiny table is sufficient — no fine-grained
// permission catalog is needed yet.
type RoleName string

const (
	// RoleOrganizationOwner has full control at Organization scope and below.
	RoleOrganizationOwner RoleName = "OrganizationOwner"
	// RoleContributor may invoke Low-risk mutating actions.
	RoleContributor RoleName = "Contributor"
	// RoleViewer may only invoke read-only (Definition.IsQuery) actions.
	RoleViewer RoleName = "Viewer"
)

// ScopeType is the granularity a RoleAssignment grants at (Core Resource
// Model §7): "Organization, Team, Project, Environment, or a specific
// Resource." Team/Project/Environment are representable today so no data
// migration is needed later, but Engine.Evaluate only actually resolves
// ScopeOrganization and ScopeResource until Resource Manager (Step 5)
// supplies real parent-chain data for the mid-tier scopes.
type ScopeType string

const (
	ScopeOrganization ScopeType = "Organization"
	ScopeTeam         ScopeType = "Team"
	ScopeProject      ScopeType = "Project"
	ScopeEnvironment  ScopeType = "Environment"
	ScopeResource     ScopeType = "Resource"
)

// Kind is RoleAssignment's resource.Kind.
const Kind = "RoleAssignment"

// RoleAssignmentSpec is RoleAssignment's Resource.Spec. Exactly one of
// SubjectUserID/SubjectAIAgentID is set, mirroring identity.Identity.
type RoleAssignmentSpec struct {
	SubjectUserID    *uuid.UUID `json:"subjectUserId,omitempty"`
	SubjectAIAgentID *uuid.UUID `json:"subjectAiAgentId,omitempty"`
	Role             RoleName   `json:"role"`
	ScopeType        ScopeType  `json:"scopeType"`
	ScopeResourceID  uuid.UUID  `json:"scopeResourceId"`
}

// mutateCapable reports which roles may invoke a mutating (non-query)
// action. Viewer may only invoke Definition.IsQuery actions, checked
// separately in rbac.go.
var mutateCapable = map[RoleName]bool{
	RoleOrganizationOwner: true,
	RoleContributor:       true,
	RoleViewer:            false,
}
