package resourcemanager

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"

	"github.com/nexus-cloud-platform/nexus/internal/action"
	"github.com/nexus-cloud-platform/nexus/internal/resource"
)

// updateResourceInput is a field diff — every field is optional, matching
// resource.UpdateInput's own "nil means don't change this field" convention
// (resource/input.go's own doc comment). There is deliberately nothing to
// reject structurally: an empty diff is a legal (if pointless) no-op update.
type updateResourceInput struct {
	Name        *string           `json:"name"`
	Labels      map[string]string `json:"labels"`
	Annotations map[string]string `json:"annotations"`
	OwnerID     *uuid.UUID        `json:"ownerId"`
	Spec        json.RawMessage   `json:"spec"`
}

func (updateResourceInput) Validate() error { return nil }

// UpdateResource is the generic primitive backing RESOURCE_MANAGER.md §5's
// UpdateResource Action — see Manager's own doc comment for the still-open
// question about direct invocation. The target Resource's current Kind is
// read first (Kind is immutable, so this can never race with the CAS
// mutation itself) both to validate a supplied Spec diff against
// SpecRegistry and to build the "<Kind>Updated" lifecycle event type.
func UpdateResource(mgr *Manager, repo resource.Repository, specs *SpecRegistry) action.Handler {
	return func(ctx context.Context, inv action.Invocation) (action.HandlerResult, error) {
		var in updateResourceInput
		if err := json.Unmarshal(inv.Input, &in); err != nil {
			return action.HandlerResult{}, err
		}

		current, err := repo.Get(ctx, inv.TargetResourceID)
		if err != nil {
			return action.HandlerResult{}, err
		}

		if len(in.Spec) > 0 {
			if err := specs.Validate(ctx, current.Metadata.Kind, in.Spec); err != nil {
				return action.HandlerResult{}, err
			}
		}

		updated, err := mgr.UpdateResource(ctx, resource.UpdateInput{
			ResourceID:      inv.TargetResourceID,
			ExpectedVersion: inv.ExpectedVersion,
			Name:            in.Name,
			Labels:          in.Labels,
			Annotations:     in.Annotations,
			OwnerID:         in.OwnerID,
			Spec:            in.Spec,
			UpdatedBy:       inv.Caller.SubjectID(),
		}, string(current.Metadata.Kind)+"Updated")
		if err != nil {
			return action.HandlerResult{}, err
		}
		return action.HandlerResult{Resource: updated}, nil
	}
}

// updateResourceDefinition builds the registered Definition for
// UpdateResource. RiskTier is declared "Varies — inherits the calling
// context's Action's declared tier" by RESOURCE_MANAGER.md §5, which
// presumes the not-yet-built internal-caller path; Medium is used as the
// conservative default for today's only real path (direct invocation).
func updateResourceDefinition(mgr *Manager, repo resource.Repository, specs *SpecRegistry) action.Definition {
	return action.Definition{
		ActionType:  "UpdateResource",
		Version:     1,
		TargetKinds: updatableKinds,
		InputSchema: jsonValidator[updateResourceInput]{},
		RiskTier:    action.RiskTierMedium,
		AIPolicy:    action.AIPolicyApprovalRequired,
		Handler:     UpdateResource(mgr, repo, specs),
	}
}
