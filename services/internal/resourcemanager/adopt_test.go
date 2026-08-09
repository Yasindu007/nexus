package resourcemanager

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/nexus-cloud-platform/nexus/internal/resource"
)

func TestNoProviderResolver_AlwaysFails(t *testing.T) {
	r := NewNoProviderResolver()
	_, err := r.Resolve(context.Background(), resource.Resource{Metadata: resource.Metadata{Kind: resource.Kind("Database")}}, "some-ref")
	if !errors.Is(err, ErrNoProviderAvailable) {
		t.Fatalf("Resolve: got %v, want ErrNoProviderAvailable", err)
	}
}

func TestAdoptResource_NoProviderResolverFailsOperation(t *testing.T) {
	mgr, repo, w := newTestManager()
	ctx := context.Background()
	orgID := uuid.New()

	in := testCreateInput(orgID, "db-1")
	in.Kind = resource.Kind("Database")
	in.ManagementMode = resource.ManagementModeObservedOnly
	created, err := mgr.CreateResource(ctx, in, "DatabaseCreated")
	if err != nil {
		t.Fatalf("CreateResource: %v", err)
	}

	handler := AdoptResource(mgr, repo, NewNoProviderResolver())
	_, err = handler(ctx, testInvocation(created.Metadata.ResourceID, created.Metadata.ResourceVersion, `{"targetRef":"cluster/db-1"}`))
	if !errors.Is(err, ErrNoProviderAvailable) {
		t.Fatalf("AdoptResource: got %v, want ErrNoProviderAvailable", err)
	}

	// The rejected adopt must not have mutated anything or enqueued an event.
	if len(w.Events()) != 1 {
		t.Fatalf("got %d enqueued events, want 1 (only the create)", len(w.Events()))
	}
	unchanged, err := repo.Get(ctx, created.Metadata.ResourceID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if unchanged.Metadata.ManagementMode != resource.ManagementModeObservedOnly {
		t.Errorf("ManagementMode = %q, want unchanged %q", unchanged.Metadata.ManagementMode, resource.ManagementModeObservedOnly)
	}
}

func TestAdoptResource_RejectsNonObservedOnly(t *testing.T) {
	mgr, repo, w := newTestManager()
	ctx := context.Background()
	orgID := uuid.New()

	created, err := mgr.CreateResource(ctx, testCreateInput(orgID, "proj-1"), "ProjectCreated")
	if err != nil {
		t.Fatalf("CreateResource: %v", err)
	}

	handler := AdoptResource(mgr, repo, NewNoProviderResolver())
	_, err = handler(ctx, testInvocation(created.Metadata.ResourceID, created.Metadata.ResourceVersion, `{"targetRef":"some-ref"}`))
	if !errors.Is(err, resource.ErrInvalidInput) {
		t.Fatalf("AdoptResource on platform-managed resource: got %v, want resource.ErrInvalidInput", err)
	}
	if len(w.Events()) != 1 {
		t.Fatalf("got %d enqueued events, want 1 (rejected adopt must not enqueue)", len(w.Events()))
	}
}

// fakeProvider lets TestAdoptResource_SuccessPath exercise AdoptResource's
// currently-unreachable-in-production success path without a real Provider
// (Step 9) existing yet.
type fakeProvider struct {
	liveState json.RawMessage
}

func (p fakeProvider) ReadLiveState(context.Context, resource.Resource) (json.RawMessage, error) {
	return p.liveState, nil
}

type fakeResolver struct {
	provider Provider
}

func (r fakeResolver) Resolve(context.Context, resource.Resource, string) (Provider, error) {
	return r.provider, nil
}

func TestAdoptResource_SuccessPath(t *testing.T) {
	mgr, repo, w := newTestManager()
	ctx := context.Background()
	orgID := uuid.New()

	in := testCreateInput(orgID, "db-1")
	in.Kind = resource.Kind("Database")
	in.ManagementMode = resource.ManagementModeObservedOnly
	created, err := mgr.CreateResource(ctx, in, "DatabaseCreated")
	if err != nil {
		t.Fatalf("CreateResource: %v", err)
	}

	resolver := fakeResolver{provider: fakeProvider{liveState: []byte(`{"engine":"postgres-live"}`)}}
	handler := AdoptResource(mgr, repo, resolver)
	result, err := handler(ctx, testInvocation(created.Metadata.ResourceID, created.Metadata.ResourceVersion, `{"targetRef":"cluster/db-1"}`))
	if err != nil {
		t.Fatalf("AdoptResource: %v", err)
	}
	if result.Resource.Metadata.ManagementMode != resource.ManagementModePlatformManaged {
		t.Errorf("ManagementMode = %q, want %q", result.Resource.Metadata.ManagementMode, resource.ManagementModePlatformManaged)
	}
	if string(result.Resource.Spec) != `{"engine":"postgres-live"}` {
		t.Errorf("Spec = %s, want the captured live state", result.Resource.Spec)
	}
	if result.OperationOutcome == nil || !result.OperationOutcome.Succeeded {
		t.Errorf("OperationOutcome = %+v, want Succeeded=true", result.OperationOutcome)
	}

	events := w.Events()
	if len(events) != 3 || events[1].Type != "DatabaseUpdated" || events[2].Type != "ResourceAdopted" {
		t.Fatalf("events = %+v, want create + DatabaseUpdated + ResourceAdopted", events)
	}
}
