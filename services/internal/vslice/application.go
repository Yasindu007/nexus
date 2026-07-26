package vslice

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/nexus-cloud-platform/nexus/internal/action"
	"github.com/nexus-cloud-platform/nexus/internal/resource"
)

// ApplicationKind is the resource.Kind DeployApplication creates.
const ApplicationKind resource.Kind = "Application"

// applicationSource is Application's Spec.Source (Git-based deployment, per
// VERTICAL_SLICE_MILESTONE.md's mapping: "Application (spec.source = Git,
// metadata.managementMode = platform-managed)").
type applicationSource struct {
	Repo string `json:"repo"`
	Ref  string `json:"ref"`
}

type applicationSpec struct {
	Source applicationSource `json:"source"`
}

type deployApplicationInput struct {
	Name   string            `json:"name"`
	Source applicationSource `json:"source"`
}

func (in deployApplicationInput) Validate() error {
	if in.Name == "" {
		return errors.New("name is required")
	}
	if in.Source.Repo == "" {
		return errors.New("source.repo is required")
	}
	return nil
}

// deployApplicationResult is DeployApplication's Operation.Status.Result
// payload once (fake-)completed.
type deployApplicationResult struct {
	Message string `json:"message"`
}

// DeployApplication is Core Resource Model §3.1's canonical long-running-
// Action example, made real: it records desired state (an Application
// Resource, spec.source = Git ref, managementMode: platform-managed) and
// returns action.OperationOutcome{Succeeded: true} — dispatcher.Dispatcher's
// runAsync goroutine then completes the Operation right after this returns,
// so the Create -> Running -> Succeeded, polled-via-GetOperation code path
// is completely real; only the "work" is instantaneous. A later step
// (Deployment Engine, Step 8, + a real Kubernetes Deployment Provider, Step
// 9) replaces only this function's body — IsLongRunning: true and the
// Handler signature don't change (log-implementation-note candidate).
func DeployApplication(repo resource.Repository) action.Handler {
	return func(ctx context.Context, inv action.Invocation) (action.HandlerResult, error) {
		var in deployApplicationInput
		if err := json.Unmarshal(inv.Input, &in); err != nil {
			return action.HandlerResult{}, err
		}

		specRaw, err := json.Marshal(applicationSpec{Source: in.Source})
		if err != nil {
			return action.HandlerResult{}, err
		}

		subject := inv.Caller.SubjectID()
		created, err := repo.Create(ctx, resource.CreateInput{
			Kind:           ApplicationKind,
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

		resultRaw, err := json.Marshal(deployApplicationResult{
			Message: "deployment recorded — no real deployment pipeline yet (Step 8)",
		})
		if err != nil {
			return action.HandlerResult{}, err
		}

		return action.HandlerResult{
			Resource:         created,
			OperationOutcome: &action.OperationOutcome{Succeeded: true, Result: resultRaw},
		}, nil
	}
}

func deployApplicationDefinition(repo resource.Repository) action.Definition {
	return action.Definition{
		ActionType:    "DeployApplication",
		Version:       1,
		TargetKinds:   []resource.Kind{ApplicationKind},
		InputSchema:   jsonValidator[deployApplicationInput]{},
		RiskTier:      action.RiskTierLow,
		AIPolicy:      action.AIPolicyAutoAllowed,
		IsLongRunning: true,
		IsCancellable: true,
		Handler:       DeployApplication(repo),
	}
}
