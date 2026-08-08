package policy

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/nexus-cloud-platform/nexus/internal/identity"
	"github.com/nexus-cloud-platform/nexus/internal/resource/resourcetest"
)

// TestFindAssignment_FollowsPagination is the regression test for the
// code-review finding that findAssignment only ever read the first 500
// RoleAssignments: GrantRoleAssignment's idempotent-retry path depends on
// findAssignment actually locating an existing grant regardless of which
// page it lands on (list order is by ResourceID, not creation order, so the
// target assignment isn't guaranteed to be on any particular page).
func TestFindAssignment_FollowsPagination(t *testing.T) {
	repo := resourcetest.New()
	ctx := context.Background()
	orgID := uuid.New()

	// Seed enough distinct RoleAssignments to force more than one 500-item
	// page to exist.
	const seedCount = 501
	for i := range seedCount {
		subjectID := uuid.New()
		subject := identity.Identity{UserID: &subjectID}
		if _, err := GrantRoleAssignment(ctx, repo, orgID, subject, RoleViewer, ScopeOrganization, orgID); err != nil {
			t.Fatalf("seed GrantRoleAssignment %d: %v", i, err)
		}
	}

	target := humanCaller()
	first, err := GrantRoleAssignment(ctx, repo, orgID, target, RoleOrganizationOwner, ScopeOrganization, orgID)
	if err != nil {
		t.Fatalf("GrantRoleAssignment target: %v", err)
	}

	// Re-granting the identical (subject, role, scope) triple hits
	// resource.ErrNameConflict internally and falls back to findAssignment
	// to return the existing grant idempotently — this must succeed
	// regardless of whether the target assignment landed on page 1 or a
	// later page among the 502 total.
	second, err := GrantRoleAssignment(ctx, repo, orgID, target, RoleOrganizationOwner, ScopeOrganization, orgID)
	if err != nil {
		t.Fatalf("idempotent re-grant: %v", err)
	}
	if first.Metadata.ResourceID != second.Metadata.ResourceID {
		t.Fatalf("expected idempotent re-grant to return the same RoleAssignment, got %s and %s",
			first.Metadata.ResourceID, second.Metadata.ResourceID)
	}
}
