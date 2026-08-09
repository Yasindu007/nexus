package resourcemanager

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/nexus-cloud-platform/nexus/internal/resource"
)

func TestSpecRegistry_Validate_UnregisteredKindIsNoop(t *testing.T) {
	r := NewSpecRegistry()
	if err := r.Validate(context.Background(), OrganizationKind, []byte(`{"anything":"goes"}`)); err != nil {
		t.Fatalf("Validate for unregistered kind: %v, want nil", err)
	}
}

func TestEnvironmentSpecSchema_Validate(t *testing.T) {
	r := NewDefaultSpecRegistry()
	ctx := context.Background()

	raw := []byte(`{"projectId":"` + uuid.New().String() + `"}`)
	if err := r.Validate(ctx, EnvironmentKind, raw); err != nil {
		t.Errorf("valid projectId: got %v, want nil", err)
	}

	if err := r.Validate(ctx, EnvironmentKind, []byte(`{"projectId":"00000000-0000-0000-0000-000000000000"}`)); !errors.Is(err, resource.ErrInvalidInput) {
		t.Errorf("nil projectId: got %v, want resource.ErrInvalidInput", err)
	}

	if err := r.Validate(ctx, EnvironmentKind, []byte(`{}`)); !errors.Is(err, resource.ErrInvalidInput) {
		t.Errorf("missing projectId: got %v, want resource.ErrInvalidInput", err)
	}

	if err := r.Validate(ctx, EnvironmentKind, []byte(`not json`)); !errors.Is(err, resource.ErrInvalidInput) {
		t.Errorf("malformed json: got %v, want resource.ErrInvalidInput", err)
	}
}

func TestDatabaseSpecSchema_Validate(t *testing.T) {
	r := NewDefaultSpecRegistry()
	ctx := context.Background()

	if err := r.Validate(ctx, DatabaseKind, []byte(`{"engine":"postgres"}`)); err != nil {
		t.Errorf("valid engine: got %v, want nil", err)
	}

	if err := r.Validate(ctx, DatabaseKind, []byte(`{"engine":""}`)); !errors.Is(err, resource.ErrInvalidInput) {
		t.Errorf("empty engine: got %v, want resource.ErrInvalidInput", err)
	}

	if err := r.Validate(ctx, DatabaseKind, []byte(`{}`)); !errors.Is(err, resource.ErrInvalidInput) {
		t.Errorf("missing engine: got %v, want resource.ErrInvalidInput", err)
	}
}
