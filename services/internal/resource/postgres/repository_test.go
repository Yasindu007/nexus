//go:build integration

package postgres

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/google/uuid"

	"github.com/nexus-cloud-platform/nexus/internal/resource"
)

func newTestRepo(t *testing.T) *Repository {
	t.Helper()
	return New(newTestPool(t))
}

func testCreateInput(orgID uuid.UUID, name string) resource.CreateInput {
	return resource.CreateInput{
		Kind:           resource.Kind("Application"),
		OrganizationID: orgID,
		Name:           name,
		ManagementMode: resource.ManagementModePlatformManaged,
		OwnerID:        uuid.New(),
		CreatedBy:      uuid.New(),
		Spec:           []byte(`{"source":"git"}`),
		InitialStatus: resource.Status{
			Phase:       resource.PhaseActive,
			DriftStatus: resource.DriftStatusUnknown,
		},
	}
}

func TestRepository_CreateGetRoundTrip(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	orgID := uuid.New()

	created, err := repo.Create(ctx, testCreateInput(orgID, "my-app"))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if created.Metadata.ResourceVersion != 1 {
		t.Errorf("expected initial ResourceVersion 1, got %d", created.Metadata.ResourceVersion)
	}

	got, err := repo.Get(ctx, created.Metadata.ResourceID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Metadata.Name != "my-app" || got.Metadata.OrganizationID != orgID {
		t.Errorf("round-trip mismatch: %+v", got.Metadata)
	}
}

func TestRepository_Get_NotFound(t *testing.T) {
	repo := newTestRepo(t)
	_, err := repo.Get(context.Background(), uuid.New())
	if !errors.Is(err, resource.ErrNotFound) {
		t.Fatalf("Get on missing id: got %v, want ErrNotFound", err)
	}
}

func TestRepository_Create_NameConflict(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	orgID := uuid.New()

	if _, err := repo.Create(ctx, testCreateInput(orgID, "dup")); err != nil {
		t.Fatalf("first Create: %v", err)
	}
	_, err := repo.Create(ctx, testCreateInput(orgID, "dup"))
	if !errors.Is(err, resource.ErrNameConflict) {
		t.Fatalf("second Create: got %v, want ErrNameConflict", err)
	}
}

// TestRepository_Create_NameConflictScopedByParent is the regression test
// for D-024 (migration 0005): two Resources with the same
// (organizationId, kind, name) but different ParentResourceID must NOT
// conflict — e.g. two Environments named "dev" in two different Projects
// of the same Organization are legitimate. Same parent + same name must
// still conflict, same as before D-024.
func TestRepository_Create_NameConflictScopedByParent(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	orgID := uuid.New()
	parentA, parentB := uuid.New(), uuid.New()

	inA := testCreateInput(orgID, "dev")
	inA.ParentResourceID = parentA
	if _, err := repo.Create(ctx, inA); err != nil {
		t.Fatalf("Create under parentA: %v", err)
	}

	// Different parent, same name: must succeed.
	inB := testCreateInput(orgID, "dev")
	inB.ParentResourceID = parentB
	if _, err := repo.Create(ctx, inB); err != nil {
		t.Fatalf("Create under parentB: got %v, want success (different parent scope)", err)
	}

	// Same parent, same name: must still conflict.
	inADup := testCreateInput(orgID, "dev")
	inADup.ParentResourceID = parentA
	_, err := repo.Create(ctx, inADup)
	if !errors.Is(err, resource.ErrNameConflict) {
		t.Fatalf("Create under parentA again: got %v, want ErrNameConflict", err)
	}
}

// TestRepository_Create_ParentResourceIDDefaultsToOrganizationID confirms
// the zero-value backward-compatibility promise D-024 makes: every existing
// caller that never sets ParentResourceID keeps today's effective
// (organizationId, kind, name) scoping, unchanged.
func TestRepository_Create_ParentResourceIDDefaultsToOrganizationID(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	orgID := uuid.New()

	created, err := repo.Create(ctx, testCreateInput(orgID, "no-parent-set"))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if created.Metadata.ParentResourceID != orgID {
		t.Fatalf("ParentResourceID = %s, want %s (default to OrganizationID)", created.Metadata.ParentResourceID, orgID)
	}
}

func TestRepository_Update_VersionMatchIncrementsVersion(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	created, err := repo.Create(ctx, testCreateInput(uuid.New(), "app"))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	newName := "renamed-app"
	updated, err := repo.Update(ctx, resource.UpdateInput{
		ResourceID:      created.Metadata.ResourceID,
		ExpectedVersion: created.Metadata.ResourceVersion,
		Name:            &newName,
		UpdatedBy:       uuid.New(),
	})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if updated.Metadata.Name != newName {
		t.Errorf("Name = %q, want %q", updated.Metadata.Name, newName)
	}
	if updated.Metadata.ResourceVersion != created.Metadata.ResourceVersion+1 {
		t.Errorf("ResourceVersion = %d, want %d", updated.Metadata.ResourceVersion, created.Metadata.ResourceVersion+1)
	}
}

func TestRepository_SetManagementMode(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	created, err := repo.Create(ctx, testCreateInput(uuid.New(), "app"))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if created.Metadata.ManagementMode != resource.ManagementModePlatformManaged {
		t.Fatalf("initial ManagementMode = %q, want %q", created.Metadata.ManagementMode, resource.ManagementModePlatformManaged)
	}

	updated, err := repo.SetManagementMode(ctx, created.Metadata.ResourceID, created.Metadata.ResourceVersion, resource.ManagementModeExpertManaged)
	if err != nil {
		t.Fatalf("SetManagementMode: %v", err)
	}
	if updated.Metadata.ManagementMode != resource.ManagementModeExpertManaged {
		t.Errorf("ManagementMode = %q, want %q", updated.Metadata.ManagementMode, resource.ManagementModeExpertManaged)
	}
	if updated.Metadata.ResourceVersion != created.Metadata.ResourceVersion+1 {
		t.Errorf("ResourceVersion = %d, want %d", updated.Metadata.ResourceVersion, created.Metadata.ResourceVersion+1)
	}

	// An ordinary Update must never be able to change ManagementMode — there
	// is no field on UpdateInput for it at all, so this is enforced at
	// compile time; SetManagementMode is the only write path.
}

func TestRepository_UpdateStatus_RejectsInvalidDriftStatus(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	created, err := repo.Create(ctx, testCreateInput(uuid.New(), "app"))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	_, err = repo.UpdateStatus(ctx, created.Metadata.ResourceID, created.Metadata.ResourceVersion, resource.Status{
		Phase:       resource.PhaseActive,
		DriftStatus: resource.DriftStatus("bogus"),
	})
	if !errors.Is(err, resource.ErrInvalidInput) {
		t.Fatalf("UpdateStatus with invalid DriftStatus: got %v, want ErrInvalidInput", err)
	}
}

func TestRepository_Update_StaleVersionConflict(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	created, err := repo.Create(ctx, testCreateInput(uuid.New(), "app"))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	staleVersion := created.Metadata.ResourceVersion
	name1 := "first-update"
	if _, err := repo.Update(ctx, resource.UpdateInput{
		ResourceID: created.Metadata.ResourceID, ExpectedVersion: staleVersion, Name: &name1, UpdatedBy: uuid.New(),
	}); err != nil {
		t.Fatalf("first Update: %v", err)
	}

	// Retry with the now-stale version: proves the atomic compare-and-swap,
	// not a read-then-write race.
	name2 := "second-update"
	_, err = repo.Update(ctx, resource.UpdateInput{
		ResourceID: created.Metadata.ResourceID, ExpectedVersion: staleVersion, Name: &name2, UpdatedBy: uuid.New(),
	})
	var conflict *resource.ErrVersionConflict
	if !errors.As(err, &conflict) {
		t.Fatalf("second Update: got %v, want *ErrVersionConflict", err)
	}
	if conflict.Expected != staleVersion || conflict.Actual != staleVersion+1 {
		t.Errorf("conflict = %+v, want Expected=%d Actual=%d", conflict, staleVersion, staleVersion+1)
	}
}

func TestRepository_Delete_SoftDeleteListInclusionExclusion(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	orgID := uuid.New()
	created, err := repo.Create(ctx, testCreateInput(orgID, "to-delete"))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	deleted, err := repo.Delete(ctx, created.Metadata.ResourceID, created.Metadata.ResourceVersion)
	if err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if deleted.Status.Phase != resource.PhaseDeleted {
		t.Errorf("Status.Phase = %q, want %q", deleted.Status.Phase, resource.PhaseDeleted)
	}

	res, err := repo.List(ctx, resource.ListOptions{OrganizationID: orgID, Kind: resource.Kind("Application")})
	if err != nil {
		t.Fatalf("List (exclude deleted): %v", err)
	}
	for _, item := range res.Items {
		if item.Metadata.ResourceID == created.Metadata.ResourceID {
			t.Errorf("deleted resource unexpectedly present in default List")
		}
	}

	res, err = repo.List(ctx, resource.ListOptions{OrganizationID: orgID, Kind: resource.Kind("Application"), IncludeDeleted: true})
	if err != nil {
		t.Fatalf("List (include deleted): %v", err)
	}
	found := false
	for _, item := range res.Items {
		if item.Metadata.ResourceID == created.Metadata.ResourceID {
			found = true
		}
	}
	if !found {
		t.Errorf("deleted resource missing from List with IncludeDeleted: true")
	}

	// Retained, not hard-deleted (§8): Get still returns it.
	if _, err := repo.Get(ctx, created.Metadata.ResourceID); err != nil {
		t.Errorf("Get on soft-deleted resource: %v", err)
	}
}

func TestRepository_List_LabelSelector(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	orgID := uuid.New()

	labeled := testCreateInput(orgID, "labeled-app")
	labeled.Labels = map[string]string{"team": "platform", "tier": "backend"}
	if _, err := repo.Create(ctx, labeled); err != nil {
		t.Fatalf("Create labeled: %v", err)
	}
	if _, err := repo.Create(ctx, testCreateInput(orgID, "unlabeled-app")); err != nil {
		t.Fatalf("Create unlabeled: %v", err)
	}

	res, err := repo.List(ctx, resource.ListOptions{
		OrganizationID: orgID,
		Kind:           resource.Kind("Application"),
		LabelSelector:  map[string]string{"team": "platform"},
	})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(res.Items) != 1 || res.Items[0].Metadata.Name != "labeled-app" {
		t.Fatalf("List with label selector = %+v, want exactly [labeled-app]", res.Items)
	}
}

func TestRepository_List_PaginationIsStableAndNonDuplicating(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	orgID := uuid.New()

	const total = 5
	for i := 0; i < total; i++ {
		if _, err := repo.Create(ctx, testCreateInput(orgID, fmt.Sprintf("app-%d", i))); err != nil {
			t.Fatalf("Create app-%d: %v", i, err)
		}
	}

	seen := map[uuid.UUID]bool{}
	cursor := ""
	for {
		res, err := repo.List(ctx, resource.ListOptions{
			OrganizationID: orgID, Kind: resource.Kind("Application"), PageSize: 2, Cursor: cursor,
		})
		if err != nil {
			t.Fatalf("List: %v", err)
		}
		for _, item := range res.Items {
			if seen[item.Metadata.ResourceID] {
				t.Fatalf("resource %s returned on more than one page", item.Metadata.ResourceID)
			}
			seen[item.Metadata.ResourceID] = true
		}
		if res.NextCursor == "" {
			break
		}
		cursor = res.NextCursor
	}
	if len(seen) != total {
		t.Fatalf("paginated through %d resources, want %d", len(seen), total)
	}
}
