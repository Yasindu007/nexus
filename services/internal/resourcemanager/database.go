package resourcemanager

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/nexus-cloud-platform/nexus/internal/action"
	"github.com/nexus-cloud-platform/nexus/internal/resource"
)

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
// no real provisioning happens yet (Infrastructure Provisioning's job,
// still unbuilt). driftStatus starts unknown; the reconciliation loop
// (reconcile package) is what eventually drives it to in-sync, via the
// stubDatabaseReconciler registered for this kind in Step 5.
func CreateDatabase(mgr *Manager) action.Handler {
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
		created, err := mgr.CreateResource(ctx, resource.CreateInput{
			Kind:           DatabaseKind,
			OrganizationID: inv.OrganizationID,
			Name:           in.Name,
			ManagementMode: resource.ManagementModePlatformManaged,
			OwnerID:        subject,
			CreatedBy:      subject,
			Spec:           specRaw,
			InitialStatus:  resource.Status{Phase: resource.PhaseActive, DriftStatus: resource.DriftStatusUnknown},
		}, "DatabaseCreated")
		if err != nil {
			return action.HandlerResult{}, err
		}
		return action.HandlerResult{Resource: created}, nil
	}
}

func createDatabaseDefinition(mgr *Manager) action.Definition {
	return action.Definition{
		ActionType:  "CreateDatabase",
		Version:     1,
		TargetKinds: []resource.Kind{DatabaseKind},
		InputSchema: jsonValidator[createDatabaseInput]{},
		RiskTier:    action.RiskTierLow,
		AIPolicy:    action.AIPolicyAutoAllowed,
		Handler:     CreateDatabase(mgr),
	}
}
