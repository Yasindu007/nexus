package resource

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

// TestPhaseDeletedMatchesMigrationLiteral guards against a silent drift
// between this constant and the hardcoded 'deleted' literal in
// db/migrations/0001_create_resources_table.up.sql's partial unique index
// predicate (a static SQL index predicate can't reference a Go constant, so
// this test is the safety net instead). If this ever fails, update the
// migration's literal to match, in the same change.
func TestPhaseDeletedMatchesMigrationLiteral(t *testing.T) {
	if PhaseDeleted != "deleted" {
		t.Fatalf("PhaseDeleted = %q, but db/migrations/0001_create_resources_table.up.sql hardcodes the literal 'deleted' in its partial unique index predicate — update both together", PhaseDeleted)
	}
}

func TestManagementMode_Valid(t *testing.T) {
	cases := []struct {
		mode  ManagementMode
		valid bool
	}{
		{ManagementModePlatformManaged, true},
		{ManagementModeExpertManaged, true},
		{ManagementModeObservedOnly, true},
		{ManagementMode("bogus"), false},
		{ManagementMode(""), false},
	}
	for _, c := range cases {
		if got := c.mode.Valid(); got != c.valid {
			t.Errorf("ManagementMode(%q).Valid() = %v, want %v", c.mode, got, c.valid)
		}
	}
}

func TestDriftStatus_Valid(t *testing.T) {
	cases := []struct {
		status DriftStatus
		valid  bool
	}{
		{DriftStatusInSync, true},
		{DriftStatusDrifted, true},
		{DriftStatusUnknown, true},
		{DriftStatus("bogus"), false},
	}
	for _, c := range cases {
		if got := c.status.Valid(); got != c.valid {
			t.Errorf("DriftStatus(%q).Valid() = %v, want %v", c.status, got, c.valid)
		}
	}
}

func TestConditionStatus_Valid(t *testing.T) {
	cases := []struct {
		status ConditionStatus
		valid  bool
	}{
		{ConditionTrue, true},
		{ConditionFalse, true},
		{ConditionUnknown, true},
		{ConditionStatus("bogus"), false},
	}
	for _, c := range cases {
		if got := c.status.Valid(); got != c.valid {
			t.Errorf("ConditionStatus(%q).Valid() = %v, want %v", c.status, got, c.valid)
		}
	}
}

func validCreateInput() CreateInput {
	return CreateInput{
		Kind:           Kind("Application"),
		OrganizationID: uuid.New(),
		Name:           "my-app",
		ManagementMode: ManagementModePlatformManaged,
		OwnerID:        uuid.New(),
		CreatedBy:      uuid.New(),
		InitialStatus:  Status{Phase: PhaseActive, DriftStatus: DriftStatusUnknown},
	}
}

func TestCreateInput_Validate(t *testing.T) {
	if err := validCreateInput().Validate(); err != nil {
		t.Fatalf("valid CreateInput failed validation: %v", err)
	}

	cases := []struct {
		name   string
		mutate func(CreateInput) CreateInput
	}{
		{"missing kind", func(in CreateInput) CreateInput { in.Kind = ""; return in }},
		{"resourceId points at uuid.Nil", func(in CreateInput) CreateInput { nilID := uuid.Nil; in.ResourceID = &nilID; return in }},
		{"missing organizationId", func(in CreateInput) CreateInput { in.OrganizationID = uuid.Nil; return in }},
		{"missing name", func(in CreateInput) CreateInput { in.Name = ""; return in }},
		{"missing ownerId", func(in CreateInput) CreateInput { in.OwnerID = uuid.Nil; return in }},
		{"missing createdBy", func(in CreateInput) CreateInput { in.CreatedBy = uuid.Nil; return in }},
		{"invalid managementMode", func(in CreateInput) CreateInput { in.ManagementMode = "bogus"; return in }},
		{"missing phase", func(in CreateInput) CreateInput { in.InitialStatus.Phase = ""; return in }},
		{"invalid driftStatus", func(in CreateInput) CreateInput { in.InitialStatus.DriftStatus = "bogus"; return in }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := c.mutate(validCreateInput()).Validate()
			if !errors.Is(err, ErrInvalidInput) {
				t.Errorf("Validate() = %v, want ErrInvalidInput", err)
			}
		})
	}
}

func TestUpdateInput_Validate(t *testing.T) {
	valid := UpdateInput{ResourceID: uuid.New(), ExpectedVersion: 1}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid UpdateInput failed validation: %v", err)
	}

	if err := (UpdateInput{}).Validate(); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("missing resourceId: Validate() = %v, want ErrInvalidInput", err)
	}
}

func TestStatus_Validate(t *testing.T) {
	valid := Status{Phase: PhaseActive, DriftStatus: DriftStatusInSync}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid Status failed validation: %v", err)
	}

	if err := (Status{DriftStatus: DriftStatusInSync}).Validate(); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("missing phase: Validate() = %v, want ErrInvalidInput", err)
	}
	if err := (Status{Phase: PhaseActive, DriftStatus: "bogus"}).Validate(); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("invalid driftStatus: Validate() = %v, want ErrInvalidInput", err)
	}
	badCondition := Status{
		Phase: PhaseActive, DriftStatus: DriftStatusInSync,
		Conditions: []Condition{{Type: "Ready", Status: "bogus"}},
	}
	if err := badCondition.Validate(); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("invalid condition status: Validate() = %v, want ErrInvalidInput", err)
	}
}

// TestOrganizationSelfReference proves the envelope supports Core Resource
// Model §2.1's documented special case: for an Organization Resource,
// OrganizationID equals ResourceID. Nothing in this package enforces that
// relationship (it's a Resource Manager / Step 5 concern for the
// Organization kind specifically) — this test only confirms the generic
// Metadata type doesn't get in the way of it.
func TestOrganizationSelfReference(t *testing.T) {
	id := uuid.New()
	meta := Metadata{
		ResourceID:     id,
		Kind:           Kind("Organization"),
		OrganizationID: id,
		Name:           "acme",
		ManagementMode: ManagementModePlatformManaged,
	}
	if meta.ResourceID != meta.OrganizationID {
		t.Fatalf("expected Organization's ResourceID == OrganizationID, got %s != %s", meta.ResourceID, meta.OrganizationID)
	}
}

// TestDecodeSpec_RoundTrip confirms Spec's json.RawMessage encoding round-trips
// cleanly through a caller-supplied type, per envelope.go's DecodeSpec helper.
func TestDecodeSpec_RoundTrip(t *testing.T) {
	type appSpec struct {
		Source string `json:"source"`
		Image  string `json:"image"`
	}
	in := appSpec{Source: "git", Image: "ghcr.io/example/app:latest"}
	raw, err := json.Marshal(in)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	res := Resource{Spec: raw}
	out, err := DecodeSpec[appSpec](res)
	if err != nil {
		t.Fatalf("DecodeSpec: %v", err)
	}
	if out != in {
		t.Fatalf("DecodeSpec round-trip mismatch: got %+v, want %+v", out, in)
	}
}

func TestDecodeSpec_Empty(t *testing.T) {
	type appSpec struct {
		Source string `json:"source"`
	}
	out, err := DecodeSpec[appSpec](Resource{})
	if err != nil {
		t.Fatalf("DecodeSpec on empty spec: %v", err)
	}
	if out != (appSpec{}) {
		t.Fatalf("expected zero value, got %+v", out)
	}
}

// operationSpec and operationStatusExtra mirror the worked example in Core
// Resource Model §3.1 — the one documented kind whose status.phase vocabulary
// deliberately diverges from the generic default (PhaseActive et al).
type operationSpec struct {
	ActionType        string      `json:"actionType"`
	ActionID          uuid.UUID   `json:"actionId"`
	TargetResourceIDs []uuid.UUID `json:"targetResourceIds"`
	Cancellable       bool        `json:"cancellable"`
}

type operationStatusExtra struct {
	ProgressPercent int    `json:"progressPercent"`
	Result          string `json:"result"`
}

// Operation's own phase vocabulary (§3.1) — deliberately not reusing this
// package's default Phase constants (PhaseActive, ...).
const (
	OperationPhasePending   Phase = "Pending"
	OperationPhaseRunning   Phase = "Running"
	OperationPhaseSucceeded Phase = "Succeeded"
	OperationPhaseFailed    Phase = "Failed"
	OperationPhaseCancelled Phase = "Cancelled"
	OperationPhaseTimedOut  Phase = "TimedOut"
)

// TestOperationShape_RoundTrip proves the generic envelope accommodates
// Operation (D-021, §3.1) — the documented worked example with a divergent
// phase vocabulary — without any special-casing in production code. This is
// a unit-test fixture only: no OperationRepository, no persisted rows, no
// Control Plane wiring. That's Step 2's job.
func TestOperationShape_RoundTrip(t *testing.T) {
	spec := operationSpec{
		ActionType:        "DeployApplication",
		ActionID:          uuid.New(),
		TargetResourceIDs: []uuid.UUID{uuid.New()},
		Cancellable:       true,
	}
	specRaw, err := json.Marshal(spec)
	if err != nil {
		t.Fatalf("marshal spec: %v", err)
	}

	extra := operationStatusExtra{ProgressPercent: 42, Result: ""}
	extraRaw, err := json.Marshal(extra)
	if err != nil {
		t.Fatalf("marshal status extra: %v", err)
	}

	op := Resource{
		Metadata: Metadata{
			ResourceID:     uuid.New(),
			Kind:           Kind("Operation"),
			OrganizationID: uuid.New(),
			CreatedAt:      time.Now().UTC(),
			UpdatedAt:      time.Now().UTC(),
		},
		Spec: specRaw,
		Status: Status{
			Phase:       OperationPhaseRunning,
			DriftStatus: DriftStatusUnknown, // Operation is never reconciled (§2.3)
			StatusExtra: extraRaw,
		},
	}

	gotSpec, err := DecodeSpec[operationSpec](op)
	if err != nil {
		t.Fatalf("DecodeSpec(operationSpec): %v", err)
	}
	if gotSpec.ActionType != spec.ActionType || gotSpec.ActionID != spec.ActionID || gotSpec.Cancellable != spec.Cancellable {
		t.Fatalf("spec round-trip mismatch: got %+v, want %+v", gotSpec, spec)
	}

	var gotExtra operationStatusExtra
	if err := json.Unmarshal(op.Status.StatusExtra, &gotExtra); err != nil {
		t.Fatalf("unmarshal status extra: %v", err)
	}
	if gotExtra != extra {
		t.Fatalf("status extra round-trip mismatch: got %+v, want %+v", gotExtra, extra)
	}

	if op.Status.DriftStatus != DriftStatusUnknown {
		t.Fatalf("Operation's DriftStatus should be %q, got %q", DriftStatusUnknown, op.Status.DriftStatus)
	}
}
