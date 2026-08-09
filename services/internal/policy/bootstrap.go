package policy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/nexus-cloud-platform/nexus/internal/identity"
	"github.com/nexus-cloud-platform/nexus/internal/resource"
)

// assignmentName is RoleAssignment's Metadata.Name: a deterministic
// composite of (subject × role × scope), since RoleAssignment has no other
// natural key. Re-granting an identical triple hits resource.ErrNameConflict
// via the envelope's own (organizationId, kind, name) uniqueness constraint,
// which GrantRoleAssignment below treats as idempotent success.
func assignmentName(subject uuid.UUID, role RoleName, scopeType ScopeType, scopeResourceID uuid.UUID) string {
	return fmt.Sprintf("%s:%s:%s:%s", subject, role, scopeType, scopeResourceID)
}

// GrantRoleAssignment creates a RoleAssignment Resource granting subject the
// given role at the given scope. It is idempotent: re-granting an identical
// (subject, role, scopeType, scopeResourceID) triple returns the existing
// RoleAssignment rather than an error.
//
// This is the mechanism vslice.CreateOrganization uses to bootstrap the
// caller as OrganizationOwner of a newly-created Organization (see
// engine.go's Evaluate doc comment) — but it is generic, not specific to
// that one case, so any future action needing to grant a RoleAssignment can
// reuse it.
func GrantRoleAssignment(ctx context.Context, repo resource.Repository, organizationID uuid.UUID, subject identity.Identity, role RoleName, scopeType ScopeType, scopeResourceID uuid.UUID) (resource.Resource, error) {
	subjectID := subject.SubjectID()

	spec := RoleAssignmentSpec{
		Role:            role,
		ScopeType:       scopeType,
		ScopeResourceID: scopeResourceID,
	}
	if subject.IsAI() {
		spec.SubjectAIAgentID = &subjectID
	} else {
		spec.SubjectUserID = &subjectID
	}
	specRaw, err := json.Marshal(spec)
	if err != nil {
		return resource.Resource{}, fmt.Errorf("marshal role assignment spec: %w", err)
	}

	created, err := repo.Create(ctx, resource.CreateInput{
		Kind:           Kind,
		OrganizationID: organizationID,
		Name:           assignmentName(subjectID, role, scopeType, scopeResourceID),
		ManagementMode: resource.ManagementModePlatformManaged,
		OwnerID:        subjectID,
		CreatedBy:      subjectID,
		Spec:           specRaw,
		InitialStatus:  resource.Status{Phase: resource.PhaseActive, DriftStatus: resource.DriftStatusUnknown},
	})
	if err == nil {
		return created, nil
	}
	if !errors.Is(err, resource.ErrNameConflict) {
		return resource.Resource{}, err
	}

	// Idempotent path: the identical grant already exists. Find it by
	// re-listing rather than by ID, since Create's failure gave us none.
	existing, findErr := findAssignment(ctx, repo, organizationID, assignmentName(subjectID, role, scopeType, scopeResourceID))
	if findErr != nil {
		return resource.Resource{}, findErr
	}
	return existing, nil
}

// findAssignment follows every page rather than reading only the first 500
// rows, the same fix already applied to assignmentsForCaller (a distinct
// function, not shared code) — a single-page read would make
// GrantRoleAssignment's idempotent-retry path incorrectly return
// resource.ErrNotFound for a grant that actually exists past the first page
// (code-review finding).
func findAssignment(ctx context.Context, repo resource.Repository, organizationID uuid.UUID, name string) (resource.Resource, error) {
	cursor := ""
	for {
		result, err := repo.List(ctx, resource.ListOptions{
			OrganizationID: organizationID,
			Kind:           Kind,
			PageSize:       500,
			Cursor:         cursor,
		})
		if err != nil {
			return resource.Resource{}, fmt.Errorf("list role assignments: %w", err)
		}
		for _, res := range result.Items {
			if res.Metadata.Name == name {
				return res, nil
			}
		}
		if result.NextCursor == "" {
			break
		}
		cursor = result.NextCursor
	}
	return resource.Resource{}, resource.ErrNotFound
}
