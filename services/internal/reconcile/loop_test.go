package reconcile

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/google/uuid"

	"github.com/nexus-cloud-platform/nexus/internal/resource"
	"github.com/nexus-cloud-platform/nexus/internal/resource/resourcetest"
)

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// fakeReconciler records the order stages were called in and lets a test
// force a specific stage to fail.
type fakeReconciler struct {
	failAt       string // "", "observe", "diff", "plan", "apply", "verify"
	calls        []string
	updateStatus func(res resource.Resource, verified VerifyResult, stepErr error) (resource.Status, error)
}

func (f *fakeReconciler) call(name string) error {
	f.calls = append(f.calls, name)
	if f.failAt == name {
		return errors.New(name + " failed")
	}
	return nil
}

func (f *fakeReconciler) Observe(context.Context, resource.Resource) (ObservedState, error) {
	return "observed", f.call("observe")
}
func (f *fakeReconciler) Diff(context.Context, resource.Resource, ObservedState) (Diff, error) {
	return "diff", f.call("diff")
}
func (f *fakeReconciler) Plan(context.Context, resource.Resource, Diff) (Plan, error) {
	return "plan", f.call("plan")
}
func (f *fakeReconciler) Apply(context.Context, resource.Resource, Plan) (ApplyResult, error) {
	return "applied", f.call("apply")
}
func (f *fakeReconciler) Verify(context.Context, resource.Resource, ApplyResult) (VerifyResult, error) {
	return "verified", f.call("verify")
}
func (f *fakeReconciler) UpdateStatus(_ context.Context, res resource.Resource, verified VerifyResult, stepErr error) (resource.Status, error) {
	f.calls = append(f.calls, "updateStatus")
	if f.updateStatus != nil {
		return f.updateStatus(res, verified, stepErr)
	}
	return resource.Status{Phase: resource.PhaseActive, DriftStatus: resource.DriftStatusInSync}, nil
}

func testResource(kind resource.Kind) resource.Resource {
	return resource.Resource{
		Metadata: resource.Metadata{ResourceID: uuid.New(), Kind: kind, ResourceVersion: 1},
		Status:   resource.Status{Phase: resource.PhaseActive, DriftStatus: resource.DriftStatusUnknown},
	}
}

func TestLoop_ReconcileOne_RunsStagesInOrderAndPersistsStatus(t *testing.T) {
	repo := resourcetest.New()
	orgID := uuid.New()
	created, err := repo.Create(context.Background(), resource.CreateInput{
		Kind: "Database", OrganizationID: orgID, Name: "db-1",
		ManagementMode: resource.ManagementModePlatformManaged, OwnerID: uuid.New(), CreatedBy: uuid.New(),
		InitialStatus: resource.Status{Phase: resource.PhaseActive, DriftStatus: resource.DriftStatusUnknown},
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	rec := &fakeReconciler{}
	registry := NewRegistry()
	registry.Register("Database", rec)
	loop := NewLoop(repo, registry, testLogger())

	if err := loop.ReconcileOne(context.Background(), created); err != nil {
		t.Fatalf("ReconcileOne: %v", err)
	}

	wantOrder := []string{"observe", "diff", "plan", "apply", "verify", "updateStatus"}
	if len(rec.calls) != len(wantOrder) {
		t.Fatalf("calls = %v, want %v", rec.calls, wantOrder)
	}
	for i, want := range wantOrder {
		if rec.calls[i] != want {
			t.Errorf("calls[%d] = %q, want %q", i, rec.calls[i], want)
		}
	}

	got, err := repo.Get(context.Background(), created.Metadata.ResourceID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Status.DriftStatus != resource.DriftStatusInSync {
		t.Errorf("DriftStatus = %q, want %q", got.Status.DriftStatus, resource.DriftStatusInSync)
	}
}

func TestLoop_ReconcileOne_StepErrorStillReachesUpdateStatus(t *testing.T) {
	repo := resourcetest.New()
	orgID := uuid.New()
	created, err := repo.Create(context.Background(), resource.CreateInput{
		Kind: "Database", OrganizationID: orgID, Name: "db-1",
		ManagementMode: resource.ManagementModePlatformManaged, OwnerID: uuid.New(), CreatedBy: uuid.New(),
		InitialStatus: resource.Status{Phase: resource.PhaseActive, DriftStatus: resource.DriftStatusUnknown},
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	var gotStepErr error
	var gotVerified VerifyResult
	rec := &fakeReconciler{
		failAt: "apply",
		updateStatus: func(res resource.Resource, verified VerifyResult, stepErr error) (resource.Status, error) {
			gotStepErr = stepErr
			gotVerified = verified
			return resource.Status{Phase: resource.PhaseActive, DriftStatus: resource.DriftStatusUnknown}, nil
		},
	}
	registry := NewRegistry()
	registry.Register("Database", rec)
	loop := NewLoop(repo, registry, testLogger())

	if err := loop.ReconcileOne(context.Background(), created); err != nil {
		t.Fatalf("ReconcileOne: %v", err)
	}

	wantOrder := []string{"observe", "diff", "plan", "apply", "updateStatus"}
	if len(rec.calls) != len(wantOrder) {
		t.Fatalf("calls = %v, want %v (verify must be skipped after apply fails)", rec.calls, wantOrder)
	}
	if gotStepErr == nil || gotStepErr.Error() != "apply failed" {
		t.Errorf("stepErr passed to UpdateStatus = %v, want \"apply failed\"", gotStepErr)
	}
	if gotVerified != nil {
		t.Errorf("verified passed to UpdateStatus = %v, want nil", gotVerified)
	}
}

func TestLoop_ReconcileOne_UnregisteredKindIsNoop(t *testing.T) {
	repo := resourcetest.New()
	registry := NewRegistry()
	loop := NewLoop(repo, registry, testLogger())

	res := testResource("Application")
	if err := loop.ReconcileOne(context.Background(), res); err != nil {
		t.Fatalf("ReconcileOne with unregistered kind: got %v, want nil", err)
	}
}

func TestLoop_ReconcileAll_ReconcilesEveryMatchingResource(t *testing.T) {
	repo := resourcetest.New()
	orgID := uuid.New()
	for _, name := range []string{"db-1", "db-2", "db-3"} {
		if _, err := repo.Create(context.Background(), resource.CreateInput{
			Kind: "Database", OrganizationID: orgID, Name: name,
			ManagementMode: resource.ManagementModePlatformManaged, OwnerID: uuid.New(), CreatedBy: uuid.New(),
			InitialStatus: resource.Status{Phase: resource.PhaseActive, DriftStatus: resource.DriftStatusUnknown},
		}); err != nil {
			t.Fatalf("Create(%s): %v", name, err)
		}
	}
	// An Application Resource, kind deliberately unregistered -- must be
	// left untouched.
	app, err := repo.Create(context.Background(), resource.CreateInput{
		Kind: "Application", OrganizationID: orgID, Name: "app-1",
		ManagementMode: resource.ManagementModePlatformManaged, OwnerID: uuid.New(), CreatedBy: uuid.New(),
		InitialStatus: resource.Status{Phase: resource.PhaseActive, DriftStatus: resource.DriftStatusUnknown},
	})
	if err != nil {
		t.Fatalf("Create(app-1): %v", err)
	}

	rec := &fakeReconciler{}
	registry := NewRegistry()
	registry.Register("Database", rec)
	loop := NewLoop(repo, registry, testLogger())
	loop.pageSize = 2 // force pagination across the 3 Database resources

	loop.reconcileAll(context.Background())

	list, err := repo.List(context.Background(), resource.ListOptions{Kind: "Database"})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	for _, res := range list.Items {
		if res.Status.DriftStatus != resource.DriftStatusInSync {
			t.Errorf("Database %s DriftStatus = %q, want %q", res.Metadata.Name, res.Status.DriftStatus, resource.DriftStatusInSync)
		}
	}

	unchanged, err := repo.Get(context.Background(), app.Metadata.ResourceID)
	if err != nil {
		t.Fatalf("Get(app): %v", err)
	}
	if unchanged.Status.DriftStatus != resource.DriftStatusUnknown {
		t.Errorf("unregistered-kind Application DriftStatus = %q, want unchanged %q", unchanged.Status.DriftStatus, resource.DriftStatusUnknown)
	}
}
