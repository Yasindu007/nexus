package resourcemanager

import (
	"context"
	"errors"
	"fmt"

	"github.com/nexus-cloud-platform/nexus/internal/action"
	"github.com/nexus-cloud-platform/nexus/internal/resource"
)

type detachResourceInput struct {
	// Confirm must be true. RESOURCE_MANAGER.md §9: DetachResource "requires
	// an explicit confirmation input; the UX Specification document owns how
	// that confirmation is presented, not this one" — this Action's own
	// input contract only enforces that the confirmation was actually given.
	Confirm bool `json:"confirm"`
}

func (in detachResourceInput) Validate() error {
	if !in.Confirm {
		return errors.New("confirm must be true")
	}
	return nil
}

// DetachResource transitions a Resource from platform-managed to
// expert-managed (RESOURCE_MANAGER.md §9): Resource Manager stops actuating
// changes but keeps observing for drift. Only valid from
// ManagementModePlatformManaged — the inverse transition is AdoptResource,
// not a second call to this Action.
func DetachResource(mgr *Manager, repo resource.Repository) action.Handler {
	return func(ctx context.Context, inv action.Invocation) (action.HandlerResult, error) {
		current, err := repo.Get(ctx, inv.TargetResourceID)
		if err != nil {
			return action.HandlerResult{}, err
		}
		if current.Metadata.ManagementMode != resource.ManagementModePlatformManaged {
			return action.HandlerResult{}, fmt.Errorf("%w: DetachResource requires managementMode=%q, got %q",
				resource.ErrInvalidInput, resource.ManagementModePlatformManaged, current.Metadata.ManagementMode)
		}

		updated, err := mgr.SetManagementMode(ctx, inv.TargetResourceID, inv.ExpectedVersion, resource.ManagementModeExpertManaged, "ResourceDetached")
		if err != nil {
			return action.HandlerResult{}, err
		}
		return action.HandlerResult{Resource: updated}, nil
	}
}

func detachResourceDefinition(mgr *Manager, repo resource.Repository) action.Definition {
	return action.Definition{
		ActionType:  "DetachResource",
		Version:     1,
		TargetKinds: updatableKinds,
		InputSchema: jsonValidator[detachResourceInput]{},
		RiskTier:    action.RiskTierMedium,
		AIPolicy:    action.AIPolicyApprovalRequired,
		Handler:     DetachResource(mgr, repo),
	}
}
