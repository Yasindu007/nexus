package reconcile

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/nexus-cloud-platform/nexus/internal/resource"
)

func TestStubDatabaseReconciler_Observe_ReturnsSpec(t *testing.T) {
	rec := NewStubDatabaseReconciler()
	res := resource.Resource{Spec: json.RawMessage(`{"engine":"postgres"}`)}

	observed, err := rec.Observe(context.Background(), res)
	if err != nil {
		t.Fatalf("Observe: %v", err)
	}
	if string(observed.(json.RawMessage)) != `{"engine":"postgres"}` {
		t.Errorf("Observe = %v, want the Resource's own Spec", observed)
	}
}

func TestStubDatabaseReconciler_UpdateStatus_CleanCycleSetsInSync(t *testing.T) {
	rec := stubDatabaseReconciler{}
	res := resource.Resource{Status: resource.Status{Phase: resource.PhaseActive, DriftStatus: resource.DriftStatusUnknown}}

	status, err := rec.UpdateStatus(context.Background(), res, "verified", nil)
	if err != nil {
		t.Fatalf("UpdateStatus: %v", err)
	}
	if status.DriftStatus != resource.DriftStatusInSync {
		t.Errorf("DriftStatus = %q, want %q", status.DriftStatus, resource.DriftStatusInSync)
	}
	if len(status.Conditions) != 1 || status.Conditions[0].Status != resource.ConditionFalse {
		t.Fatalf("Conditions = %+v, want one False Reconciling condition", status.Conditions)
	}
	if err := status.Validate(); err != nil {
		t.Errorf("resulting Status fails Validate: %v", err)
	}
}

func TestStubDatabaseReconciler_UpdateStatus_FailedCycleSetsUnknownAndCondition(t *testing.T) {
	rec := stubDatabaseReconciler{}
	res := resource.Resource{Status: resource.Status{Phase: resource.PhaseActive, DriftStatus: resource.DriftStatusInSync}}

	status, err := rec.UpdateStatus(context.Background(), res, nil, errors.New("provider unreachable"))
	if err != nil {
		t.Fatalf("UpdateStatus: %v", err)
	}
	if status.DriftStatus != resource.DriftStatusUnknown {
		t.Errorf("DriftStatus = %q, want %q", status.DriftStatus, resource.DriftStatusUnknown)
	}
	if len(status.Conditions) != 1 || status.Conditions[0].Status != resource.ConditionTrue || status.Conditions[0].Message != "provider unreachable" {
		t.Fatalf("Conditions = %+v, want one True Reconciling condition with the step error's message", status.Conditions)
	}
	if err := status.Validate(); err != nil {
		t.Errorf("resulting Status fails Validate: %v", err)
	}
}

func TestStubDatabaseReconciler_UpdateStatus_ReplacesExistingConditionInPlace(t *testing.T) {
	rec := stubDatabaseReconciler{}
	res := resource.Resource{Status: resource.Status{
		Phase:       resource.PhaseActive,
		DriftStatus: resource.DriftStatusUnknown,
		Conditions:  []resource.Condition{{Type: reconcilingConditionType, Status: resource.ConditionTrue, Message: "stale"}},
	}}

	status, err := rec.UpdateStatus(context.Background(), res, "verified", nil)
	if err != nil {
		t.Fatalf("UpdateStatus: %v", err)
	}
	if len(status.Conditions) != 1 {
		t.Fatalf("Conditions = %+v, want exactly 1 (replaced in place, not appended)", status.Conditions)
	}
	if status.Conditions[0].Status != resource.ConditionFalse || status.Conditions[0].Message == "stale" {
		t.Errorf("Conditions[0] = %+v, want the fresh False condition, not the stale one", status.Conditions[0])
	}
}
