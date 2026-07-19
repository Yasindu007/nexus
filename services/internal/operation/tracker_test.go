package operation

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/nexus-cloud-platform/nexus/internal/resource"
	"github.com/nexus-cloud-platform/nexus/internal/resource/resourcetest"
)

func newTestTracker() (*Tracker, *resourcetest.Repository) {
	repo := resourcetest.New()
	return NewTracker(repo), repo
}

func testCreateInput() CreateInput {
	return CreateInput{
		OrganizationID:    uuid.New(),
		ActionType:        "DeployApplication",
		ActionID:          uuid.New(),
		TargetResourceIDs: []uuid.UUID{uuid.New()},
		Cancellable:       true,
		CreatedBy:         uuid.New(),
	}
}

func TestTracker_Create(t *testing.T) {
	tracker, _ := newTestTracker()
	ctx := context.Background()

	res, err := tracker.Create(ctx, testCreateInput())
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if res.Metadata.Kind != Kind {
		t.Errorf("Kind = %q, want %q", res.Metadata.Kind, Kind)
	}
	if res.Status.Phase != PhasePending {
		t.Errorf("Phase = %q, want %q", res.Status.Phase, PhasePending)
	}
	if res.Status.DriftStatus != resource.DriftStatusUnknown {
		t.Errorf("DriftStatus = %q, want %q", res.Status.DriftStatus, resource.DriftStatusUnknown)
	}
	if res.Metadata.ManagementMode != resource.ManagementModeObservedOnly {
		t.Errorf("ManagementMode = %q, want %q", res.Metadata.ManagementMode, resource.ManagementModeObservedOnly)
	}
}

func TestTracker_Create_NameNeverCollides(t *testing.T) {
	tracker, _ := newTestTracker()
	ctx := context.Background()
	in := testCreateInput()

	if _, err := tracker.Create(ctx, in); err != nil {
		t.Fatalf("first Create: %v", err)
	}
	if _, err := tracker.Create(ctx, in); err != nil {
		t.Fatalf("second Create with identical input: %v", err)
	}
}

func TestTracker_PhaseTransitions(t *testing.T) {
	tracker, _ := newTestTracker()
	ctx := context.Background()

	res, err := tracker.Create(ctx, testCreateInput())
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	id := res.Metadata.ResourceID
	version := res.Metadata.ResourceVersion

	res, err = tracker.MarkRunning(ctx, id, version, 25)
	if err != nil {
		t.Fatalf("MarkRunning: %v", err)
	}
	if res.Status.Phase != PhaseRunning {
		t.Errorf("Phase = %q, want %q", res.Status.Phase, PhaseRunning)
	}
	version = res.Metadata.ResourceVersion

	resultRaw, _ := json.Marshal(map[string]string{"ok": "true"})
	res, err = tracker.Complete(ctx, id, version, resultRaw)
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if res.Status.Phase != PhaseSucceeded {
		t.Errorf("Phase = %q, want %q", res.Status.Phase, PhaseSucceeded)
	}
	if !Terminal(res.Status.Phase) {
		t.Error("expected Succeeded to be Terminal")
	}
}

func TestTracker_Fail(t *testing.T) {
	tracker, _ := newTestTracker()
	ctx := context.Background()

	res, err := tracker.Create(ctx, testCreateInput())
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	res, err = tracker.Fail(ctx, res.Metadata.ResourceID, res.Metadata.ResourceVersion, errors.New("boom"))
	if err != nil {
		t.Fatalf("Fail: %v", err)
	}
	if res.Status.Phase != PhaseFailed {
		t.Errorf("Phase = %q, want %q", res.Status.Phase, PhaseFailed)
	}

	var extra StatusExtra
	if err := json.Unmarshal(res.Status.StatusExtra, &extra); err != nil {
		t.Fatalf("unmarshal status extra: %v", err)
	}
	if extra.ErrorMessage != "boom" {
		t.Errorf("ErrorMessage = %q, want %q", extra.ErrorMessage, "boom")
	}
}

func TestTracker_Cancel(t *testing.T) {
	tracker, _ := newTestTracker()
	ctx := context.Background()

	res, err := tracker.Create(ctx, testCreateInput())
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	res, err = tracker.Cancel(ctx, res.Metadata.ResourceID, res.Metadata.ResourceVersion)
	if err != nil {
		t.Fatalf("Cancel: %v", err)
	}
	if res.Status.Phase != PhaseCancelled {
		t.Errorf("Phase = %q, want %q", res.Status.Phase, PhaseCancelled)
	}
}

func TestTracker_TransitionAfterTerminal_ErrAlreadyTerminal(t *testing.T) {
	tracker, _ := newTestTracker()
	ctx := context.Background()

	res, err := tracker.Create(ctx, testCreateInput())
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	res, err = tracker.Complete(ctx, res.Metadata.ResourceID, res.Metadata.ResourceVersion, nil)
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}

	if _, err := tracker.Cancel(ctx, res.Metadata.ResourceID, res.Metadata.ResourceVersion); !errors.Is(err, ErrAlreadyTerminal) {
		t.Errorf("Cancel after terminal: got %v, want ErrAlreadyTerminal", err)
	}
	if _, err := tracker.MarkRunning(ctx, res.Metadata.ResourceID, res.Metadata.ResourceVersion, 50); !errors.Is(err, ErrAlreadyTerminal) {
		t.Errorf("MarkRunning after terminal: got %v, want ErrAlreadyTerminal", err)
	}
}

func TestTracker_Get(t *testing.T) {
	tracker, _ := newTestTracker()
	ctx := context.Background()

	created, err := tracker.Create(ctx, testCreateInput())
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	got, err := tracker.Get(ctx, created.Metadata.ResourceID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Metadata.ResourceID != created.Metadata.ResourceID {
		t.Errorf("Get returned wrong resource")
	}
}

func TestTracker_Get_WrongKind(t *testing.T) {
	repo := resourcetest.New()
	tracker := NewTracker(repo)
	ctx := context.Background()

	other, err := repo.Create(ctx, resource.CreateInput{
		Kind: "Application", OrganizationID: uuid.New(), Name: "app",
		ManagementMode: resource.ManagementModePlatformManaged,
		OwnerID:        uuid.New(), CreatedBy: uuid.New(),
		InitialStatus: resource.Status{Phase: resource.PhaseActive, DriftStatus: resource.DriftStatusUnknown},
	})
	if err != nil {
		t.Fatalf("Create (Application): %v", err)
	}

	if _, err := tracker.Get(ctx, other.Metadata.ResourceID); !errors.Is(err, resource.ErrNotFound) {
		t.Errorf("Get on non-Operation kind: got %v, want ErrNotFound", err)
	}
}

func TestTerminal(t *testing.T) {
	cases := []struct {
		phase Phase
		want  bool
	}{
		{PhasePending, false},
		{PhaseRunning, false},
		{PhaseSucceeded, true},
		{PhaseFailed, true},
		{PhaseCancelled, true},
		{PhaseTimedOut, true},
	}
	for _, c := range cases {
		if got := Terminal(c.phase); got != c.want {
			t.Errorf("Terminal(%q) = %v, want %v", c.phase, got, c.want)
		}
	}
}
