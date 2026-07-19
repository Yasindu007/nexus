package vslice

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"

	"github.com/nexus-cloud-platform/nexus/internal/action"
	"github.com/nexus-cloud-platform/nexus/internal/resource"
)

// EnvironmentKind is the resource.Kind CreateEnvironment creates.
const EnvironmentKind resource.Kind = "Environment"

// environmentSpec is Environment's Resource.Spec — records which Project it
// belongs to (D-016's Organization -> Team -> Project -> Environment ->
// Application hierarchy). Nothing in Step 2 walks this reference for RBAC
// purposes yet (policy.Engine only resolves Organization/Resource scope,
// see policy/engine.go) — it's stored for Resource Manager (Step 5) to build
// real hierarchy-aware behavior on top of.
type environmentSpec struct {
	ProjectID uuid.UUID `json:"projectId"`
}

type createEnvironmentInput struct {
	Name      string    `json:"name"`
	ProjectID uuid.UUID `json:"projectId"`
}

func (in createEnvironmentInput) Validate() error {
	if in.Name == "" {
		return errors.New("name is required")
	}
	if in.ProjectID == uuid.Nil {
		return errors.New("projectId is required")
	}
	return nil
}

// CreateEnvironment creates an Environment Resource scoped to
// inv.OrganizationID.
func CreateEnvironment(repo resource.Repository) action.Handler {
	return func(ctx context.Context, inv action.Invocation) (action.HandlerResult, error) {
		var in createEnvironmentInput
		if err := json.Unmarshal(inv.Input, &in); err != nil {
			return action.HandlerResult{}, err
		}

		specRaw, err := json.Marshal(environmentSpec{ProjectID: in.ProjectID})
		if err != nil {
			return action.HandlerResult{}, err
		}

		subject := inv.Caller.SubjectID()
		created, err := repo.Create(ctx, resource.CreateInput{
			Kind:           EnvironmentKind,
			OrganizationID: inv.OrganizationID,
			Name:           in.Name,
			ManagementMode: resource.ManagementModePlatformManaged,
			OwnerID:        subject,
			CreatedBy:      subject,
			Spec:           specRaw,
			InitialStatus:  resource.Status{Phase: resource.PhaseActive, DriftStatus: resource.DriftStatusUnknown},
		})
		if err != nil {
			return action.HandlerResult{}, err
		}
		return action.HandlerResult{Resource: created}, nil
	}
}

func createEnvironmentDefinition(repo resource.Repository) action.Definition {
	return action.Definition{
		ActionType:  "CreateEnvironment",
		Version:     1,
		TargetKinds: []resource.Kind{EnvironmentKind},
		InputSchema: jsonValidator[createEnvironmentInput]{},
		RiskTier:    action.RiskTierLow,
		AIPolicy:    action.AIPolicyAutoAllowed,
		Handler:     CreateEnvironment(repo),
	}
}
