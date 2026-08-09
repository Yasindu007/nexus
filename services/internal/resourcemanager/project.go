package resourcemanager

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/nexus-cloud-platform/nexus/internal/action"
	"github.com/nexus-cloud-platform/nexus/internal/resource"
)

type createProjectInput struct {
	Name string `json:"name"`
}

func (in createProjectInput) Validate() error {
	if in.Name == "" {
		return errors.New("name is required")
	}
	return nil
}

// CreateProject creates a Project Resource scoped to inv.OrganizationID
// (resolved by httpapi from the POST /organizations/{organizationId}/projects
// URL, per API Standards §1's documented creation-sugar example).
func CreateProject(mgr *Manager) action.Handler {
	return func(ctx context.Context, inv action.Invocation) (action.HandlerResult, error) {
		var in createProjectInput
		if err := json.Unmarshal(inv.Input, &in); err != nil {
			return action.HandlerResult{}, err
		}

		subject := inv.Caller.SubjectID()
		created, err := mgr.CreateResource(ctx, resource.CreateInput{
			Kind:           ProjectKind,
			OrganizationID: inv.OrganizationID,
			Name:           in.Name,
			ManagementMode: resource.ManagementModePlatformManaged,
			OwnerID:        subject,
			CreatedBy:      subject,
			InitialStatus:  resource.Status{Phase: resource.PhaseActive, DriftStatus: resource.DriftStatusUnknown},
		}, "ProjectCreated")
		if err != nil {
			return action.HandlerResult{}, err
		}
		return action.HandlerResult{Resource: created}, nil
	}
}

func createProjectDefinition(mgr *Manager) action.Definition {
	return action.Definition{
		ActionType:  "CreateProject",
		Version:     1,
		TargetKinds: []resource.Kind{ProjectKind},
		InputSchema: jsonValidator[createProjectInput]{},
		RiskTier:    action.RiskTierLow,
		AIPolicy:    action.AIPolicyAutoAllowed,
		Handler:     CreateProject(mgr),
	}
}
