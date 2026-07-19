package vslice

import (
	"context"

	"github.com/nexus-cloud-platform/nexus/internal/action"
	"github.com/nexus-cloud-platform/nexus/internal/resource"
)

// GetApplicationStatus reads back an Application Resource's status. This is
// a permanent thin pass-through — the *data* gets richer once Resource
// Manager (Step 5) actually reconciles Application status, but this
// handler's shape doesn't change.
func GetApplicationStatus(repo resource.Repository) action.Handler {
	return func(ctx context.Context, inv action.Invocation) (action.HandlerResult, error) {
		res, err := repo.Get(ctx, inv.TargetResourceID)
		if err != nil {
			return action.HandlerResult{}, err
		}
		if res.Metadata.Kind != ApplicationKind {
			return action.HandlerResult{}, resource.ErrNotFound
		}
		return action.HandlerResult{Resource: res}, nil
	}
}

func getApplicationStatusDefinition(repo resource.Repository) action.Definition {
	return action.Definition{
		ActionType:  "GetApplicationStatus",
		Version:     1,
		TargetKinds: []resource.Kind{ApplicationKind},
		RiskTier:    action.RiskTierLow,
		AIPolicy:    action.AIPolicyAutoAllowed,
		IsQuery:     true,
		Handler:     GetApplicationStatus(repo),
	}
}
