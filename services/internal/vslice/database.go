package vslice

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/nexus-cloud-platform/nexus/internal/action"
	"github.com/nexus-cloud-platform/nexus/internal/resource"
)

// DatabaseKind is the resource.Kind CreateDatabase creates.
const DatabaseKind resource.Kind = "Database"

type databaseSpec struct {
	Engine string `json:"engine"`
}

type createDatabaseInput struct {
	Name   string `json:"name"`
	Engine string `json:"engine"`
}

func (in createDatabaseInput) Validate() error {
	if in.Name == "" {
		return errors.New("name is required")
	}
	if in.Engine == "" {
		return errors.New("engine is required")
	}
	return nil
}

// CreateDatabase creates a Database Resource recording the desired engine —
// no real provisioning happens (that's Infrastructure Provisioning /
// Deployment Engine's job, see doc.go). RESOURCE_MANAGER.md §9 explicitly
// assigns DatabaseReconciler to "Workloads and implemented by the
// Deployment Engine domain service," not Resource Manager — Database stays
// here in vslice's temporary scaffolding, alongside DeployApplication,
// until that context exists, rather than living in internal/resourcemanager
// (a code-review finding on the first attempt to move it there).
func CreateDatabase(repo resource.Repository) action.Handler {
	return func(ctx context.Context, inv action.Invocation) (action.HandlerResult, error) {
		var in createDatabaseInput
		if err := json.Unmarshal(inv.Input, &in); err != nil {
			return action.HandlerResult{}, err
		}

		specRaw, err := json.Marshal(databaseSpec{Engine: in.Engine})
		if err != nil {
			return action.HandlerResult{}, err
		}

		subject := inv.Caller.SubjectID()
		created, err := repo.Create(ctx, resource.CreateInput{
			Kind:           DatabaseKind,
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

func createDatabaseDefinition(repo resource.Repository) action.Definition {
	return action.Definition{
		ActionType:  "CreateDatabase",
		Version:     1,
		TargetKinds: []resource.Kind{DatabaseKind},
		InputSchema: jsonValidator[createDatabaseInput]{},
		RiskTier:    action.RiskTierLow,
		AIPolicy:    action.AIPolicyAutoAllowed,
		Handler:     CreateDatabase(repo),
	}
}
