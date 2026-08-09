package resourcemanager

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/nexus-cloud-platform/nexus/internal/action"
	"github.com/nexus-cloud-platform/nexus/internal/policy"
	"github.com/nexus-cloud-platform/nexus/internal/resource"
)

type createOrganizationInput struct {
	Name string `json:"name"`
}

func (in createOrganizationInput) Validate() error {
	if in.Name == "" {
		return errors.New("name is required")
	}
	return nil
}

// CreateOrganization creates an Organization Resource and grants the calling
// human caller a bootstrap OrganizationOwner RoleAssignment on it (see
// policy.Engine.Evaluate's doc comment for why CreateOrganization is
// policy-permitted for any authenticated human caller in the first place).
//
// Core Resource Model §2.1 documents that, for an Organization Resource,
// Metadata.OrganizationID equals its own Metadata.ResourceID. This handler
// pre-generates that shared ID and passes it as both CreateInput.ResourceID
// and CreateInput.OrganizationID, so the invariant holds exactly as
// documented — no throwaway/inert field.
//
// The Organization Create and the bootstrap RoleAssignment grant remain two
// separate, non-atomic writes (policy.GrantRoleAssignment's own Create call
// isn't routed through Manager) — a known, already-tracked gap
// (IMPLEMENTATION_NOTES.md), not something Manager's per-mutation outbox
// atomicity fixes; that needs cross-aggregate sagas, deferred past Step 5.
func CreateOrganization(mgr *Manager, repo resource.Repository) action.Handler {
	return func(ctx context.Context, inv action.Invocation) (action.HandlerResult, error) {
		var in createOrganizationInput
		if err := json.Unmarshal(inv.Input, &in); err != nil {
			return action.HandlerResult{}, err
		}

		subject := inv.Caller.SubjectID()
		orgSelfID := uuid.New()
		created, err := mgr.CreateResource(ctx, resource.CreateInput{
			Kind:           OrganizationKind,
			ResourceID:     &orgSelfID,
			OrganizationID: orgSelfID,
			Name:           in.Name,
			ManagementMode: resource.ManagementModePlatformManaged,
			OwnerID:        subject,
			CreatedBy:      subject,
			InitialStatus:  resource.Status{Phase: resource.PhaseActive, DriftStatus: resource.DriftStatusUnknown},
		}, "OrganizationCreated")
		if err != nil {
			return action.HandlerResult{}, err
		}

		orgID := created.Metadata.ResourceID
		if _, err := policy.GrantRoleAssignment(ctx, repo, orgID, inv.Caller, policy.RoleOrganizationOwner, policy.ScopeOrganization, orgID); err != nil {
			return action.HandlerResult{}, fmt.Errorf("grant bootstrap role assignment: %w", err)
		}

		return action.HandlerResult{Resource: created}, nil
	}
}

// createOrganizationDefinition builds the registered Definition for
// CreateOrganization.
func createOrganizationDefinition(mgr *Manager, repo resource.Repository) action.Definition {
	return action.Definition{
		ActionType:  "CreateOrganization",
		Version:     1,
		TargetKinds: []resource.Kind{OrganizationKind},
		InputSchema: jsonValidator[createOrganizationInput]{},
		RiskTier:    action.RiskTierMedium,
		AIPolicy:    action.AIPolicyAutoAllowed,
		Handler:     CreateOrganization(mgr, repo),
	}
}
