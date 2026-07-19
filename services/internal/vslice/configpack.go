package vslice

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/nexus-cloud-platform/nexus/internal/action"
	"github.com/nexus-cloud-platform/nexus/internal/resource"
)

// ConfigurationPackKind is the resource.Kind CreateConfigurationPack creates.
const ConfigurationPackKind resource.Kind = "ConfigurationPack"

type configurationPackSpec struct {
	Entries map[string]string `json:"entries"`
}

type createConfigurationPackInput struct {
	Name    string            `json:"name"`
	Entries map[string]string `json:"entries"`
}

func (in createConfigurationPackInput) Validate() error {
	if in.Name == "" {
		return errors.New("name is required")
	}
	return nil
}

// CreateConfigurationPack creates a ConfigurationPack Resource holding
// plain, non-sensitive key/value configuration — Secret (secret.go) is the
// separate kind for anything sensitive.
func CreateConfigurationPack(repo resource.Repository) action.Handler {
	return func(ctx context.Context, inv action.Invocation) (action.HandlerResult, error) {
		var in createConfigurationPackInput
		if err := json.Unmarshal(inv.Input, &in); err != nil {
			return action.HandlerResult{}, err
		}

		specRaw, err := json.Marshal(configurationPackSpec{Entries: in.Entries})
		if err != nil {
			return action.HandlerResult{}, err
		}

		subject := inv.Caller.SubjectID()
		created, err := repo.Create(ctx, resource.CreateInput{
			Kind:           ConfigurationPackKind,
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

func createConfigurationPackDefinition(repo resource.Repository) action.Definition {
	return action.Definition{
		ActionType:  "CreateConfigurationPack",
		Version:     1,
		TargetKinds: []resource.Kind{ConfigurationPackKind},
		InputSchema: jsonValidator[createConfigurationPackInput]{},
		RiskTier:    action.RiskTierLow,
		AIPolicy:    action.AIPolicyAutoAllowed,
		Handler:     CreateConfigurationPack(repo),
	}
}
