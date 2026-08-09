package resourcemanager

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/nexus-cloud-platform/nexus/internal/resource"
	"github.com/nexus-cloud-platform/nexus/internal/resource/resourcetest"
)

func TestSpecRegistry_Validate_UnregisteredKindIsNoop(t *testing.T) {
	r := NewSpecRegistry()
	current := resource.Resource{Metadata: resource.Metadata{Kind: OrganizationKind}}
	if err := r.Validate(context.Background(), current, []byte(`{"anything":"goes"}`)); err != nil {
		t.Fatalf("Validate for unregistered kind: %v, want nil", err)
	}
}

func TestEnvironmentSpecSchema_Validate(t *testing.T) {
	repo := resourcetest.New()
	ctx := context.Background()
	orgID := uuid.New()
	otherOrgID := uuid.New()

	project, err := repo.Create(ctx, resource.CreateInput{
		Kind: ProjectKind, OrganizationID: orgID, Name: "proj-1",
		ManagementMode: resource.ManagementModePlatformManaged, OwnerID: uuid.New(), CreatedBy: uuid.New(),
		InitialStatus: resource.Status{Phase: resource.PhaseActive, DriftStatus: resource.DriftStatusUnknown},
	})
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	otherOrgProject, err := repo.Create(ctx, resource.CreateInput{
		Kind: ProjectKind, OrganizationID: otherOrgID, Name: "other-proj",
		ManagementMode: resource.ManagementModePlatformManaged, OwnerID: uuid.New(), CreatedBy: uuid.New(),
		InitialStatus: resource.Status{Phase: resource.PhaseActive, DriftStatus: resource.DriftStatusUnknown},
	})
	if err != nil {
		t.Fatalf("create other-org project: %v", err)
	}

	r := NewDefaultSpecRegistry(repo)
	current := resource.Resource{Metadata: resource.Metadata{Kind: EnvironmentKind, OrganizationID: orgID}}

	raw := []byte(`{"projectId":"` + project.Metadata.ResourceID.String() + `"}`)
	if err := r.Validate(ctx, current, raw); err != nil {
		t.Errorf("valid, same-org projectId: got %v, want nil", err)
	}

	// Security-review finding: UpdateResource must not be usable to repoint
	// an Environment's projectId at a Project belonging to a different
	// Organization -- the same cross-org check CreateEnvironment performs
	// at creation time.
	crossOrgRaw := []byte(`{"projectId":"` + otherOrgProject.Metadata.ResourceID.String() + `"}`)
	if err := r.Validate(ctx, current, crossOrgRaw); !errors.Is(err, resource.ErrInvalidInput) {
		t.Errorf("cross-org projectId: got %v, want resource.ErrInvalidInput", err)
	}

	nonexistentRaw := []byte(`{"projectId":"` + uuid.New().String() + `"}`)
	if err := r.Validate(ctx, current, nonexistentRaw); !errors.Is(err, resource.ErrInvalidInput) {
		t.Errorf("nonexistent projectId: got %v, want resource.ErrInvalidInput", err)
	}

	if err := r.Validate(ctx, current, []byte(`{"projectId":"00000000-0000-0000-0000-000000000000"}`)); !errors.Is(err, resource.ErrInvalidInput) {
		t.Errorf("nil projectId: got %v, want resource.ErrInvalidInput", err)
	}

	if err := r.Validate(ctx, current, []byte(`{}`)); !errors.Is(err, resource.ErrInvalidInput) {
		t.Errorf("missing projectId: got %v, want resource.ErrInvalidInput", err)
	}

	if err := r.Validate(ctx, current, []byte(`not json`)); !errors.Is(err, resource.ErrInvalidInput) {
		t.Errorf("malformed json: got %v, want resource.ErrInvalidInput", err)
	}
}

func TestDatabaseSpecSchema_Validate(t *testing.T) {
	r := NewDefaultSpecRegistry(resourcetest.New())
	ctx := context.Background()
	current := resource.Resource{Metadata: resource.Metadata{Kind: resource.Kind("Database")}}

	if err := r.Validate(ctx, current, []byte(`{"engine":"postgres"}`)); err != nil {
		t.Errorf("valid engine: got %v, want nil", err)
	}

	if err := r.Validate(ctx, current, []byte(`{"engine":""}`)); !errors.Is(err, resource.ErrInvalidInput) {
		t.Errorf("empty engine: got %v, want resource.ErrInvalidInput", err)
	}

	if err := r.Validate(ctx, current, []byte(`{}`)); !errors.Is(err, resource.ErrInvalidInput) {
		t.Errorf("missing engine: got %v, want resource.ErrInvalidInput", err)
	}
}
