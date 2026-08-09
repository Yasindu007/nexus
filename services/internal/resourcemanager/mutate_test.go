package resourcemanager

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/nexus-cloud-platform/nexus/internal/action"
	"github.com/nexus-cloud-platform/nexus/internal/identity"
	"github.com/nexus-cloud-platform/nexus/internal/resource"
)

func testInvocation(resourceID uuid.UUID, expectedVersion int64, input string) action.Invocation {
	userID := uuid.New()
	return action.Invocation{
		Caller:           identity.Identity{UserID: &userID},
		TargetResourceID: resourceID,
		ExpectedVersion:  expectedVersion,
		Input:            json.RawMessage(input),
	}
}

func TestUpdateResource_UpdatesNameAndEnqueuesEvent(t *testing.T) {
	mgr, repo, w := newTestManager()
	ctx := context.Background()
	orgID := uuid.New()

	created, err := mgr.CreateResource(ctx, testCreateInput(orgID, "proj-1"), "ProjectCreated")
	if err != nil {
		t.Fatalf("CreateResource: %v", err)
	}

	handler := UpdateResource(mgr, repo, NewDefaultSpecRegistry(repo))
	result, err := handler(ctx, testInvocation(created.Metadata.ResourceID, created.Metadata.ResourceVersion, `{"name":"proj-1-renamed"}`))
	if err != nil {
		t.Fatalf("UpdateResource handler: %v", err)
	}
	if result.Resource.Metadata.Name != "proj-1-renamed" {
		t.Errorf("Name = %q, want %q", result.Resource.Metadata.Name, "proj-1-renamed")
	}

	events := w.Events()
	if len(events) != 2 || events[1].Type != "ProjectUpdated" {
		t.Fatalf("events = %+v, want create + ProjectUpdated", events)
	}
}

func TestUpdateResource_InvalidSpecRejected(t *testing.T) {
	mgr, repo, w := newTestManager()
	ctx := context.Background()
	orgID := uuid.New()

	in := testCreateInput(orgID, "env-1")
	in.Kind = EnvironmentKind
	in.Spec = []byte(`{"projectId":"` + uuid.New().String() + `"}`)
	created, err := mgr.CreateResource(ctx, in, "EnvironmentCreated")
	if err != nil {
		t.Fatalf("CreateResource: %v", err)
	}

	handler := UpdateResource(mgr, repo, NewDefaultSpecRegistry(repo))
	_, err = handler(ctx, testInvocation(created.Metadata.ResourceID, created.Metadata.ResourceVersion, `{"spec":{"projectId":""}}`))
	if !errors.Is(err, resource.ErrInvalidInput) {
		t.Fatalf("UpdateResource with invalid spec: got %v, want resource.ErrInvalidInput", err)
	}

	// Rejected before the mutation: only the CreateResource event should be
	// enqueued, not a second one for the rejected update.
	if len(w.Events()) != 1 {
		t.Fatalf("got %d enqueued events, want 1 (rejected update must not enqueue)", len(w.Events()))
	}
}

func TestArchiveResource_SetsPhaseArchivedAndEnqueuesEvent(t *testing.T) {
	mgr, repo, w := newTestManager()
	ctx := context.Background()
	orgID := uuid.New()

	created, err := mgr.CreateResource(ctx, testCreateInput(orgID, "proj-1"), "ProjectCreated")
	if err != nil {
		t.Fatalf("CreateResource: %v", err)
	}

	handler := ArchiveResource(mgr, repo)
	result, err := handler(ctx, testInvocation(created.Metadata.ResourceID, created.Metadata.ResourceVersion, `{}`))
	if err != nil {
		t.Fatalf("ArchiveResource handler: %v", err)
	}
	if result.Resource.Status.Phase != resource.PhaseArchived {
		t.Errorf("Phase = %q, want %q", result.Resource.Status.Phase, resource.PhaseArchived)
	}

	events := w.Events()
	if len(events) != 2 || events[1].Type != "ProjectArchived" {
		t.Fatalf("events = %+v, want create + ProjectArchived", events)
	}
}

func TestDetachResourceInput_Validate_RequiresConfirm(t *testing.T) {
	if err := (detachResourceInput{Confirm: false}).Validate(); err == nil {
		t.Fatal("Validate with Confirm=false: got nil, want an error")
	}
	if err := (detachResourceInput{Confirm: true}).Validate(); err != nil {
		t.Fatalf("Validate with Confirm=true: got %v, want nil", err)
	}
}

func TestDetachResource_TransitionsToExpertManagedAndEnqueuesEvent(t *testing.T) {
	mgr, repo, w := newTestManager()
	ctx := context.Background()
	orgID := uuid.New()

	created, err := mgr.CreateResource(ctx, testCreateInput(orgID, "proj-1"), "ProjectCreated")
	if err != nil {
		t.Fatalf("CreateResource: %v", err)
	}

	handler := DetachResource(mgr, repo)
	result, err := handler(ctx, testInvocation(created.Metadata.ResourceID, created.Metadata.ResourceVersion, `{"confirm":true}`))
	if err != nil {
		t.Fatalf("DetachResource handler: %v", err)
	}
	if result.Resource.Metadata.ManagementMode != resource.ManagementModeExpertManaged {
		t.Errorf("ManagementMode = %q, want %q", result.Resource.Metadata.ManagementMode, resource.ManagementModeExpertManaged)
	}

	events := w.Events()
	if len(events) != 2 || events[1].Type != "ResourceDetached" {
		t.Fatalf("events = %+v, want create + ResourceDetached", events)
	}
}

func TestDetachResource_RejectsNonPlatformManaged(t *testing.T) {
	mgr, repo, w := newTestManager()
	ctx := context.Background()
	orgID := uuid.New()

	in := testCreateInput(orgID, "proj-1")
	in.ManagementMode = resource.ManagementModeObservedOnly
	created, err := mgr.CreateResource(ctx, in, "ProjectCreated")
	if err != nil {
		t.Fatalf("CreateResource: %v", err)
	}

	handler := DetachResource(mgr, repo)
	_, err = handler(ctx, testInvocation(created.Metadata.ResourceID, created.Metadata.ResourceVersion, `{"confirm":true}`))
	if !errors.Is(err, resource.ErrInvalidInput) {
		t.Fatalf("DetachResource on observed-only resource: got %v, want resource.ErrInvalidInput", err)
	}
	if len(w.Events()) != 1 {
		t.Fatalf("got %d enqueued events, want 1 (rejected detach must not enqueue)", len(w.Events()))
	}
}
