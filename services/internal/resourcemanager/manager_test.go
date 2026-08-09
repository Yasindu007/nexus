package resourcemanager

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/nexus-cloud-platform/nexus/internal/outbox/outboxtest"
	"github.com/nexus-cloud-platform/nexus/internal/resource"
	"github.com/nexus-cloud-platform/nexus/internal/resource/resourcetest"
)

func testCreateInput(orgID uuid.UUID, name string) resource.CreateInput {
	return resource.CreateInput{
		Kind:           resource.Kind("Project"),
		OrganizationID: orgID,
		Name:           name,
		ManagementMode: resource.ManagementModePlatformManaged,
		OwnerID:        uuid.New(),
		CreatedBy:      uuid.New(),
		Spec:           []byte(`{}`),
		InitialStatus: resource.Status{
			Phase:       resource.PhaseActive,
			DriftStatus: resource.DriftStatusUnknown,
		},
	}
}

func newTestManager() (*Manager, *resourcetest.Repository, *outboxtest.Writer) {
	repo := resourcetest.New()
	w := outboxtest.New()
	return NewManager(repo, w), repo, w
}

func TestManager_CreateResource_EnqueuesEventAtomically(t *testing.T) {
	mgr, _, w := newTestManager()
	ctx := context.Background()
	orgID := uuid.New()

	created, err := mgr.CreateResource(ctx, testCreateInput(orgID, "proj-1"), "ProjectCreated")
	if err != nil {
		t.Fatalf("CreateResource: %v", err)
	}

	events := w.Events()
	if len(events) != 1 {
		t.Fatalf("got %d enqueued events, want 1", len(events))
	}
	ev := events[0]
	if ev.Type != "ProjectCreated" {
		t.Errorf("Type = %q, want %q", ev.Type, "ProjectCreated")
	}
	if ev.AggregateID != created.Metadata.ResourceID {
		t.Errorf("AggregateID = %s, want %s", ev.AggregateID, created.Metadata.ResourceID)
	}
	if len(ev.Payload) == 0 {
		t.Error("Payload is empty, want a marshaled lifecycleEventPayload")
	}
}

func TestManager_CreateResource_NameConflictEnqueuesNothing(t *testing.T) {
	mgr, _, w := newTestManager()
	ctx := context.Background()
	orgID := uuid.New()

	if _, err := mgr.CreateResource(ctx, testCreateInput(orgID, "proj-1"), "ProjectCreated"); err != nil {
		t.Fatalf("first CreateResource: %v", err)
	}

	_, err := mgr.CreateResource(ctx, testCreateInput(orgID, "proj-1"), "ProjectCreated")
	if !errors.Is(err, resource.ErrNameConflict) {
		t.Fatalf("second CreateResource: got %v, want resource.ErrNameConflict", err)
	}

	if len(w.Events()) != 1 {
		t.Fatalf("got %d enqueued events after the failed create, want 1 (only the first success)", len(w.Events()))
	}
}

func TestManager_UpdateResource_EnqueuesEvent(t *testing.T) {
	mgr, _, w := newTestManager()
	ctx := context.Background()
	orgID := uuid.New()

	created, err := mgr.CreateResource(ctx, testCreateInput(orgID, "proj-1"), "ProjectCreated")
	if err != nil {
		t.Fatalf("CreateResource: %v", err)
	}

	newName := "proj-1-renamed"
	updated, err := mgr.UpdateResource(ctx, resource.UpdateInput{
		ResourceID:      created.Metadata.ResourceID,
		ExpectedVersion: created.Metadata.ResourceVersion,
		Name:            &newName,
		UpdatedBy:       uuid.New(),
	}, "ProjectUpdated")
	if err != nil {
		t.Fatalf("UpdateResource: %v", err)
	}
	if updated.Metadata.Name != newName {
		t.Errorf("Name = %q, want %q", updated.Metadata.Name, newName)
	}

	events := w.Events()
	if len(events) != 2 {
		t.Fatalf("got %d enqueued events, want 2 (create + update)", len(events))
	}
	if events[1].Type != "ProjectUpdated" {
		t.Errorf("second event Type = %q, want %q", events[1].Type, "ProjectUpdated")
	}
}

func TestManager_ArchiveResource_SetsPhaseArchivedPreservesDriftStatus(t *testing.T) {
	mgr, _, w := newTestManager()
	ctx := context.Background()
	orgID := uuid.New()

	in := testCreateInput(orgID, "proj-1")
	in.InitialStatus.DriftStatus = resource.DriftStatusInSync
	created, err := mgr.CreateResource(ctx, in, "ProjectCreated")
	if err != nil {
		t.Fatalf("CreateResource: %v", err)
	}

	archived, err := mgr.ArchiveResource(ctx, created.Metadata.ResourceID, created.Metadata.ResourceVersion, "ProjectArchived")
	if err != nil {
		t.Fatalf("ArchiveResource: %v", err)
	}
	if archived.Status.Phase != resource.PhaseArchived {
		t.Errorf("Phase = %q, want %q", archived.Status.Phase, resource.PhaseArchived)
	}
	if archived.Status.DriftStatus != resource.DriftStatusInSync {
		t.Errorf("DriftStatus = %q, want %q (must be preserved, not reset)", archived.Status.DriftStatus, resource.DriftStatusInSync)
	}

	events := w.Events()
	if len(events) != 2 || events[1].Type != "ProjectArchived" {
		t.Fatalf("events = %+v, want create + ProjectArchived", events)
	}
}

func TestManager_ArchiveResource_NotFoundEnqueuesNothing(t *testing.T) {
	mgr, _, w := newTestManager()
	ctx := context.Background()

	_, err := mgr.ArchiveResource(ctx, uuid.New(), 1, "ProjectArchived")
	if !errors.Is(err, resource.ErrNotFound) {
		t.Fatalf("ArchiveResource: got %v, want resource.ErrNotFound", err)
	}
	if len(w.Events()) != 0 {
		t.Fatalf("got %d enqueued events, want 0", len(w.Events()))
	}
}

func TestManager_SetManagementMode_EnqueuesEvent(t *testing.T) {
	mgr, _, w := newTestManager()
	ctx := context.Background()
	orgID := uuid.New()

	created, err := mgr.CreateResource(ctx, testCreateInput(orgID, "proj-1"), "ProjectCreated")
	if err != nil {
		t.Fatalf("CreateResource: %v", err)
	}

	updated, err := mgr.SetManagementMode(ctx, created.Metadata.ResourceID, created.Metadata.ResourceVersion, resource.ManagementModeExpertManaged, "ResourceDetached")
	if err != nil {
		t.Fatalf("SetManagementMode: %v", err)
	}
	if updated.Metadata.ManagementMode != resource.ManagementModeExpertManaged {
		t.Errorf("ManagementMode = %q, want %q", updated.Metadata.ManagementMode, resource.ManagementModeExpertManaged)
	}

	events := w.Events()
	if len(events) != 2 || events[1].Type != "ResourceDetached" {
		t.Fatalf("events = %+v, want create + ResourceDetached", events)
	}
}

// TestManager_RejectsMutatingDeletedResource is the regression test for the
// code-review finding that UpdateResource/ArchiveResource/SetManagementMode
// could mutate an already soft-deleted Resource: the version CAS alone
// doesn't catch a caller who legitimately holds the current, correct
// ExpectedVersion of a Resource deleted since they last read it.
func TestManager_RejectsMutatingDeletedResource(t *testing.T) {
	mgr, repo, w := newTestManager()
	ctx := context.Background()
	orgID := uuid.New()

	created, err := mgr.CreateResource(ctx, testCreateInput(orgID, "proj-1"), "ProjectCreated")
	if err != nil {
		t.Fatalf("CreateResource: %v", err)
	}
	deleted, err := repo.Delete(ctx, created.Metadata.ResourceID, created.Metadata.ResourceVersion)
	if err != nil {
		t.Fatalf("Delete: %v", err)
	}

	name := "renamed"
	_, err = mgr.UpdateResource(ctx, resource.UpdateInput{
		ResourceID: deleted.Metadata.ResourceID, ExpectedVersion: deleted.Metadata.ResourceVersion,
		Name: &name, UpdatedBy: uuid.New(),
	}, "ProjectUpdated")
	if !errors.Is(err, resource.ErrInvalidInput) {
		t.Errorf("UpdateResource on deleted resource: got %v, want resource.ErrInvalidInput", err)
	}

	_, err = mgr.ArchiveResource(ctx, deleted.Metadata.ResourceID, deleted.Metadata.ResourceVersion, "ProjectArchived")
	if !errors.Is(err, resource.ErrInvalidInput) {
		t.Errorf("ArchiveResource on deleted resource: got %v, want resource.ErrInvalidInput", err)
	}

	_, err = mgr.SetManagementMode(ctx, deleted.Metadata.ResourceID, deleted.Metadata.ResourceVersion, resource.ManagementModeExpertManaged, "ResourceDetached")
	if !errors.Is(err, resource.ErrInvalidInput) {
		t.Errorf("SetManagementMode on deleted resource: got %v, want resource.ErrInvalidInput", err)
	}

	if len(w.Events()) != 1 {
		t.Fatalf("got %d enqueued events, want 1 (only the original create; every rejected mutation must enqueue nothing)", len(w.Events()))
	}

	unchanged, err := repo.Get(ctx, created.Metadata.ResourceID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if unchanged.Status.Phase != resource.PhaseDeleted {
		t.Errorf("Phase = %q, want it to remain %q", unchanged.Status.Phase, resource.PhaseDeleted)
	}
}
