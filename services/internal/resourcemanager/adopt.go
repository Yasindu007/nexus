package resourcemanager

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/nexus-cloud-platform/nexus/internal/action"
	"github.com/nexus-cloud-platform/nexus/internal/resource"
)

type adoptResourceInput struct {
	// TargetRef identifies the live infrastructure to read state from
	// (e.g. a cluster/namespace/resource-name reference) — its exact shape
	// is a Step 9 (Kubernetes Deployment Provider) concern; this Action
	// just passes it through to ProviderResolver.Resolve opaquely.
	TargetRef string `json:"targetRef"`
}

func (in adoptResourceInput) Validate() error {
	if in.TargetRef == "" {
		return errors.New("targetRef is required")
	}
	return nil
}

type adoptResourceResult struct {
	Message string `json:"message"`
}

// AdoptResource transitions a Resource from observed-only to
// platform-managed (RESOURCE_MANAGER.md §9): reads live infrastructure
// state via the resolved Provider, captures it as the new baseline Spec via
// Manager.UpdateResource, then flips ManagementMode via
// Manager.SetManagementMode, emitting ResourceAdopted — two separate
// atomic mutations, each with its own lifecycle event, per §9's own
// numbered steps. Long-running (dispatcher.invokeLongRunning): the
// live-state read is not guaranteed to be fast. Not cancellable — a
// partially-completed adopt (state captured but managementMode not yet
// flipped, or vice versa) has no clean midpoint to cancel back to.
//
// Step 5 has no real Provider (Kubernetes Deployment Provider is Step 9),
// so every invocation's resolver is noProviderResolver: Resolve always
// returns ErrNoProviderAvailable, the Handler returns that error, and
// dispatcher.runAsync marks the Operation Failed — exactly the failure
// mode RESOURCE_MANAGER.md §11's table specifies for "can't read live
// state." The success path below is real code, just currently unreachable
// until Step 9 supplies a real ProviderResolver — this function's body
// doesn't change then, same precedent as vslice.DeployApplication.
func AdoptResource(mgr *Manager, repo resource.Repository, resolver ProviderResolver) action.Handler {
	return func(ctx context.Context, inv action.Invocation) (action.HandlerResult, error) {
		var in adoptResourceInput
		if err := json.Unmarshal(inv.Input, &in); err != nil {
			return action.HandlerResult{}, err
		}

		current, err := repo.Get(ctx, inv.TargetResourceID)
		if err != nil {
			return action.HandlerResult{}, err
		}
		if current.Metadata.ManagementMode != resource.ManagementModeObservedOnly {
			return action.HandlerResult{}, fmt.Errorf("%w: AdoptResource requires managementMode=%q, got %q",
				resource.ErrInvalidInput, resource.ManagementModeObservedOnly, current.Metadata.ManagementMode)
		}

		provider, err := resolver.Resolve(ctx, current, in.TargetRef)
		if err != nil {
			return action.HandlerResult{}, err
		}

		liveState, err := provider.ReadLiveState(ctx, current)
		if err != nil {
			return action.HandlerResult{}, err
		}

		updated, err := mgr.UpdateResource(ctx, resource.UpdateInput{
			ResourceID:      inv.TargetResourceID,
			ExpectedVersion: inv.ExpectedVersion,
			Spec:            liveState,
			UpdatedBy:       inv.Caller.SubjectID(),
		}, string(current.Metadata.Kind)+"Updated")
		if err != nil {
			return action.HandlerResult{}, err
		}

		adopted, err := mgr.SetManagementMode(ctx, inv.TargetResourceID, updated.Metadata.ResourceVersion, resource.ManagementModePlatformManaged, "ResourceAdopted")
		if err != nil {
			return action.HandlerResult{}, err
		}

		resultRaw, err := json.Marshal(adoptResourceResult{Message: "adopted: live state captured as new spec baseline"})
		if err != nil {
			return action.HandlerResult{}, err
		}

		return action.HandlerResult{
			Resource:         adopted,
			OperationOutcome: &action.OperationOutcome{Succeeded: true, Result: resultRaw},
		}, nil
	}
}

func adoptResourceDefinition(mgr *Manager, repo resource.Repository, resolver ProviderResolver) action.Definition {
	return action.Definition{
		ActionType:    "AdoptResource",
		Version:       1,
		TargetKinds:   updatableKinds,
		InputSchema:   jsonValidator[adoptResourceInput]{},
		RiskTier:      action.RiskTierMedium,
		AIPolicy:      action.AIPolicyApprovalRequired,
		IsLongRunning: true,
		IsCancellable: false,
		Handler:       AdoptResource(mgr, repo, resolver),
	}
}
