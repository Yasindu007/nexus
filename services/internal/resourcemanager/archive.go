package resourcemanager

import (
	"context"

	"github.com/nexus-cloud-platform/nexus/internal/action"
	"github.com/nexus-cloud-platform/nexus/internal/resource"
)

// archiveResourceInput carries nothing beyond what Invocation already gives
// a Handler (resourceId from the URL, resourceVersion from If-Match) — see
// RESOURCE_MANAGER.md §5's action table.
type archiveResourceInput struct{}

func (archiveResourceInput) Validate() error { return nil }

// ArchiveResource is the generic primitive backing RESOURCE_MANAGER.md §5's
// ArchiveResource Action — see Manager's own doc comment for the still-open
// question about direct invocation. The target's current Kind is read
// first to build the "<Kind>Archived" lifecycle event type;
// Manager.ArchiveResource itself re-reads the Resource inside its own
// transaction to preserve DriftStatus/Conditions/StatusExtra.
func ArchiveResource(mgr *Manager, repo resource.Repository) action.Handler {
	return func(ctx context.Context, inv action.Invocation) (action.HandlerResult, error) {
		current, err := repo.Get(ctx, inv.TargetResourceID)
		if err != nil {
			return action.HandlerResult{}, err
		}

		archived, err := mgr.ArchiveResource(ctx, inv.TargetResourceID, inv.ExpectedVersion, string(current.Metadata.Kind)+"Archived")
		if err != nil {
			return action.HandlerResult{}, err
		}
		return action.HandlerResult{Resource: archived}, nil
	}
}

func archiveResourceDefinition(mgr *Manager, repo resource.Repository) action.Definition {
	return action.Definition{
		ActionType:  "ArchiveResource",
		Version:     1,
		TargetKinds: updatableKinds,
		InputSchema: jsonValidator[archiveResourceInput]{},
		RiskTier:    action.RiskTierMedium,
		AIPolicy:    action.AIPolicyApprovalRequired,
		Handler:     ArchiveResource(mgr, repo),
	}
}
