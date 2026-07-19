package vslice

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/nexus-cloud-platform/nexus/internal/action"
	"github.com/nexus-cloud-platform/nexus/internal/resource"
)

// SecretKind is the resource.Kind CreateSecret creates.
const SecretKind resource.Kind = "Secret"

// secretSpec stores the secret value as plain JSON — NOT encrypted, NOT
// production-safe. Real secret handling (encryption at rest, a pluggable
// secret backend) is Configuration & Secrets Service's job (Step 7, D-020),
// which is exactly why that step's CLAUDE.md workflow calls for a mandatory
// security-review pass of its own. This handler exists only so the Vertical
// Slice's "inject secrets" step has something to invoke; flagged again here
// for THIS step's mandatory security-review pass so it isn't mistaken for
// real secret storage in the meantime.
type secretSpec struct {
	Value string `json:"value"`
}

type createSecretInput struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

func (in createSecretInput) Validate() error {
	if in.Name == "" {
		return errors.New("name is required")
	}
	if in.Value == "" {
		return errors.New("value is required")
	}
	return nil
}

// CreateSecret creates a Secret Resource. See secretSpec's doc comment: this
// stores the value as plain JSON, not encrypted.
func CreateSecret(repo resource.Repository) action.Handler {
	return func(ctx context.Context, inv action.Invocation) (action.HandlerResult, error) {
		var in createSecretInput
		if err := json.Unmarshal(inv.Input, &in); err != nil {
			return action.HandlerResult{}, err
		}

		specRaw, err := json.Marshal(secretSpec{Value: in.Value})
		if err != nil {
			return action.HandlerResult{}, err
		}

		subject := inv.Caller.SubjectID()
		created, err := repo.Create(ctx, resource.CreateInput{
			Kind:           SecretKind,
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

func createSecretDefinition(repo resource.Repository) action.Definition {
	return action.Definition{
		ActionType:  "CreateSecret",
		Version:     1,
		TargetKinds: []resource.Kind{SecretKind},
		InputSchema: jsonValidator[createSecretInput]{},
		RiskTier:    action.RiskTierLow,
		AIPolicy:    action.AIPolicyAutoAllowed,
		Handler:     CreateSecret(repo),
	}
}
