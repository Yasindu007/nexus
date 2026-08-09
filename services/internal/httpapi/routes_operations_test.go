package httpapi

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"github.com/nexus-cloud-platform/nexus/internal/action"
	"github.com/nexus-cloud-platform/nexus/internal/audit"
	"github.com/nexus-cloud-platform/nexus/internal/dispatcher"
	"github.com/nexus-cloud-platform/nexus/internal/eventbus"
	"github.com/nexus-cloud-platform/nexus/internal/identity"
	"github.com/nexus-cloud-platform/nexus/internal/operation"
	"github.com/nexus-cloud-platform/nexus/internal/policy"
	"github.com/nexus-cloud-platform/nexus/internal/resource/resourcetest"
)

// noopAuditRepo discards every record — sufficient for tests that never
// assert on the audit trail.
type noopAuditRepo struct{}

func (noopAuditRepo) Append(ctx context.Context, rec audit.Record) error { return nil }
func (noopAuditRepo) ListByActionID(ctx context.Context, actionID uuid.UUID) ([]audit.Record, error) {
	return nil, nil
}
func (noopAuditRepo) ListByOperationID(ctx context.Context, operationID uuid.UUID) ([]audit.Record, error) {
	return nil, nil
}

func newTestServerForOperations() (*httptest.Server, uuid.UUID, uuid.UUID) {
	repo := resourcetest.New()
	reg := action.NewCatalog()
	ops := operation.NewTracker(repo)
	pol := policy.NewEngine(repo)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	disp := dispatcher.New(reg, pol, ops, noopAuditRepo{}, eventbus.NoopPublisher{}, logger)

	server := NewServer(disp, reg, ops, pol, repo, identity.InsecureDevResolver{}, nil, logger)

	// Owner creates an Organization + bootstrap grant, then a long-running
	// Operation, exactly as vslice.CreateOrganization/DeployApplication would.
	ownerID := uuid.New()
	owner := identity.Identity{UserID: &ownerID}
	orgID := uuid.New()
	if _, err := policy.GrantRoleAssignment(context.Background(), repo, orgID, owner, policy.RoleOrganizationOwner, policy.ScopeOrganization, orgID); err != nil {
		panic(err)
	}
	op, err := ops.Create(context.Background(), operation.CreateInput{
		OrganizationID: orgID, ActionType: "DeployApplication", ActionID: uuid.New(),
		Cancellable: true, CreatedBy: ownerID,
	})
	if err != nil {
		panic(err)
	}

	return httptest.NewServer(server.Mux()), op.Metadata.ResourceID, ownerID
}

// TestGetOperationHandler_DeniesUnrelatedCaller is a regression test for the
// security-review finding that GetOperation had no authorization check at
// all: any authenticated caller — even one with zero RoleAssignments
// anywhere — could read any Organization's Operation record.
func TestGetOperationHandler_DeniesUnrelatedCaller(t *testing.T) {
	server, opID, ownerID := newTestServerForOperations()
	defer server.Close()

	// The owner can read their own Operation.
	req, _ := http.NewRequest(http.MethodGet, server.URL+"/v1/operations/"+opID.String(), nil)
	req.Header.Set(identity.DebugUserIDHeader, ownerID.String())
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("owner request: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("owner GetOperation: status = %d, want 200", resp.StatusCode)
	}

	// An unrelated caller with no RoleAssignment anywhere must be denied.
	intruderID := uuid.New()
	req, _ = http.NewRequest(http.MethodGet, server.URL+"/v1/operations/"+opID.String(), nil)
	req.Header.Set(identity.DebugUserIDHeader, intruderID.String())
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("intruder request: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("intruder GetOperation: status = %d, want 403 POLICY_DENIED", resp.StatusCode)
	}
}

// TestGetOperationHandler_AuthorizesAgainstTargetResource is the regression
// test for the code-review finding that GetOperation authorized against the
// Operation's own resource ID instead of its actual target: a caller
// holding only a narrow Resource-scope grant on the resource the original
// long-running action targeted (not on the Operation resource itself, which
// nothing ever grants a RoleAssignment against, and with no
// Organization-scope grant at all) must still be able to poll the
// resulting Operation.
func TestGetOperationHandler_AuthorizesAgainstTargetResource(t *testing.T) {
	repo := resourcetest.New()
	reg := action.NewCatalog()
	ops := operation.NewTracker(repo)
	pol := policy.NewEngine(repo)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	disp := dispatcher.New(reg, pol, ops, noopAuditRepo{}, eventbus.NoopPublisher{}, logger)
	server := NewServer(disp, reg, ops, pol, repo, identity.InsecureDevResolver{}, nil, logger)
	httpServer := httptest.NewServer(server.Mux())
	defer httpServer.Close()

	orgID := uuid.New()
	targetResourceID := uuid.New()

	callerID := uuid.New()
	caller := identity.Identity{UserID: &callerID}
	if _, err := policy.GrantRoleAssignment(context.Background(), repo, orgID, caller, policy.RoleContributor, policy.ScopeResource, targetResourceID); err != nil {
		t.Fatalf("GrantRoleAssignment: %v", err)
	}

	op, err := ops.Create(context.Background(), operation.CreateInput{
		OrganizationID: orgID, ActionType: "SomeAction", ActionID: uuid.New(),
		TargetResourceIDs: []uuid.UUID{targetResourceID}, CreatedBy: callerID,
	})
	if err != nil {
		t.Fatalf("ops.Create: %v", err)
	}

	req, _ := http.NewRequest(http.MethodGet, httpServer.URL+"/v1/operations/"+op.Metadata.ResourceID.String(), nil)
	req.Header.Set(identity.DebugUserIDHeader, callerID.String())
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GetOperation with only a Resource-scope grant on the target: status = %d, want 200", resp.StatusCode)
	}
}
