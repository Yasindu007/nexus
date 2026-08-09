package resourcemanager

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/nexus-cloud-platform/nexus/internal/action"
	"github.com/nexus-cloud-platform/nexus/internal/resource"
)

// environmentSpec is Environment's Resource.Spec — records which Project it
// belongs to (D-016's Organization -> Team -> Project -> Environment ->
// Application hierarchy). Metadata.ParentResourceID (D-024) is the
// envelope-level containment reference used for name-uniqueness scoping;
// this Spec field is the same relationship, kept here too since Spec is
// what every caller decoding an Environment already looks at for
// kind-specific data (policy.Engine's scope-walk still only resolves
// Organization/Resource scope as of Step 5 — see
// IMPLEMENTATION_NOTES.md's 2026-07-19 Step 2 entry).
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
// inv.OrganizationID, parented to in.ProjectID (D-024). Validates that
// in.ProjectID actually exists, is a Project, and belongs to the caller's
// Organization before creating — closing the gap Step 2's vslice.
// CreateEnvironment explicitly deferred here (IMPLEMENTATION_NOTES.md).
func CreateEnvironment(mgr *Manager, repo resource.Repository) action.Handler {
	return func(ctx context.Context, inv action.Invocation) (action.HandlerResult, error) {
		var in createEnvironmentInput
		if err := json.Unmarshal(inv.Input, &in); err != nil {
			return action.HandlerResult{}, err
		}

		project, err := repo.Get(ctx, in.ProjectID)
		if err != nil {
			if errors.Is(err, resource.ErrNotFound) {
				return action.HandlerResult{}, fmt.Errorf("%w: projectId does not exist", resource.ErrInvalidInput)
			}
			return action.HandlerResult{}, err
		}
		if project.Metadata.Kind != ProjectKind {
			return action.HandlerResult{}, fmt.Errorf("%w: projectId does not refer to a Project", resource.ErrInvalidInput)
		}
		if project.Metadata.OrganizationID != inv.OrganizationID {
			return action.HandlerResult{}, fmt.Errorf("%w: projectId does not belong to this organization", resource.ErrInvalidInput)
		}

		specRaw, err := json.Marshal(environmentSpec{ProjectID: in.ProjectID})
		if err != nil {
			return action.HandlerResult{}, err
		}

		subject := inv.Caller.SubjectID()
		created, err := mgr.CreateResource(ctx, resource.CreateInput{
			Kind:             EnvironmentKind,
			OrganizationID:   inv.OrganizationID,
			ParentResourceID: in.ProjectID,
			Name:             in.Name,
			ManagementMode:   resource.ManagementModePlatformManaged,
			OwnerID:          subject,
			CreatedBy:        subject,
			Spec:             specRaw,
			InitialStatus:    resource.Status{Phase: resource.PhaseActive, DriftStatus: resource.DriftStatusUnknown},
		}, "EnvironmentCreated")
		if err != nil {
			return action.HandlerResult{}, err
		}
		return action.HandlerResult{Resource: created}, nil
	}
}

func createEnvironmentDefinition(mgr *Manager, repo resource.Repository) action.Definition {
	return action.Definition{
		ActionType:  "CreateEnvironment",
		Version:     1,
		TargetKinds: []resource.Kind{EnvironmentKind},
		InputSchema: jsonValidator[createEnvironmentInput]{},
		RiskTier:    action.RiskTierLow,
		AIPolicy:    action.AIPolicyAutoAllowed,
		Handler:     CreateEnvironment(mgr, repo),
	}
}
