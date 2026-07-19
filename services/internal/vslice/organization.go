package vslice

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

// OrganizationKind is the resource.Kind CreateOrganization creates.
const OrganizationKind resource.Kind = "Organization"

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
// Metadata.OrganizationID equals its own Metadata.ResourceID. Step 1's
// Repository.Create has no way to honor that: it always generates
// ResourceID internally and never accepts a caller-supplied one, so there is
// no value this handler could pass as OrganizationID that's guaranteed to
// equal the ResourceID Create assigns. Rather than work around this with a
// raw SQL write bypassing the Repository (which internal/resource/postgres's
// package doc comment specifically rules out), this handler passes a
// throwaway UUID for the required field and treats the created Resource's
// own ResourceID as the organization's real identity everywhere else
// (RoleAssignment's OrganizationID, the value returned to and then reused by
// the caller for CreateProject etc.) — exactly what an API caller naturally
// does by capturing the response's resourceId. The self-reference field
// itself is left inert. Log-implementation-note candidate: Resource Manager
// (Step 5) should resolve this properly, e.g. by extending Repository.Create
// to accept an optional pre-generated ID for self-referential kinds.
func CreateOrganization(repo resource.Repository) action.Handler {
	return func(ctx context.Context, inv action.Invocation) (action.HandlerResult, error) {
		var in createOrganizationInput
		if err := json.Unmarshal(inv.Input, &in); err != nil {
			return action.HandlerResult{}, err
		}

		subject := inv.Caller.SubjectID()
		created, err := repo.Create(ctx, resource.CreateInput{
			Kind:           OrganizationKind,
			OrganizationID: uuid.New(), // see doc comment above
			Name:           in.Name,
			ManagementMode: resource.ManagementModePlatformManaged,
			OwnerID:        subject,
			CreatedBy:      subject,
			InitialStatus:  resource.Status{Phase: resource.PhaseActive, DriftStatus: resource.DriftStatusUnknown},
		})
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
func createOrganizationDefinition(repo resource.Repository) action.Definition {
	return action.Definition{
		ActionType:  "CreateOrganization",
		Version:     1,
		TargetKinds: []resource.Kind{OrganizationKind},
		InputSchema: jsonValidator[createOrganizationInput]{},
		RiskTier:    action.RiskTierLow,
		AIPolicy:    action.AIPolicyAutoAllowed,
		Handler:     CreateOrganization(repo),
	}
}
