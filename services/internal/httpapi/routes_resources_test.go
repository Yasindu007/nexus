package httpapi

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/nexus-cloud-platform/nexus/internal/action"
	"github.com/nexus-cloud-platform/nexus/internal/cpactions"
	"github.com/nexus-cloud-platform/nexus/internal/dispatcher"
	"github.com/nexus-cloud-platform/nexus/internal/eventbus"
	"github.com/nexus-cloud-platform/nexus/internal/identity"
	"github.com/nexus-cloud-platform/nexus/internal/operation"
	"github.com/nexus-cloud-platform/nexus/internal/outbox/outboxtest"
	"github.com/nexus-cloud-platform/nexus/internal/policy"
	"github.com/nexus-cloud-platform/nexus/internal/resource"
	"github.com/nexus-cloud-platform/nexus/internal/resource/resourcetest"
	"github.com/nexus-cloud-platform/nexus/internal/resourcemanager"
	"github.com/nexus-cloud-platform/nexus/internal/vslice"
)

func newTestServerForResources(t *testing.T) (*httptest.Server, resource.Repository) {
	t.Helper()
	repo := resourcetest.New()
	reg := action.NewCatalog()
	ops := operation.NewTracker(repo)
	pol := policy.NewEngine(repo)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	if err := cpactions.RegisterAll(reg, ops); err != nil {
		t.Fatalf("cpactions.RegisterAll: %v", err)
	}
	if err := vslice.RegisterAll(reg, repo); err != nil {
		t.Fatalf("vslice.RegisterAll: %v", err)
	}
	mgr := resourcemanager.NewManager(repo, outboxtest.New())
	if err := resourcemanager.RegisterAll(reg, mgr, repo, resourcemanager.NewDefaultSpecRegistry(repo), resourcemanager.NewNoProviderResolver()); err != nil {
		t.Fatalf("resourcemanager.RegisterAll: %v", err)
	}

	disp := dispatcher.New(reg, pol, ops, noopAuditRepo{}, eventbus.NoopPublisher{}, logger)
	server := NewServer(disp, reg, ops, pol, repo, identity.InsecureDevResolver{}, nil, logger)
	return httptest.NewServer(server.Mux()), repo
}

// TestGetApplicationStatusHandler_RejectsWrongKind is the regression test
// for the code-review finding that getApplicationStatusHandler never
// checked the fetched resource's Kind before dispatching — dispatcher.Invoke
// doesn't enforce Definition.TargetKinds against the actual resource, so
// without this route-level guard a Resource-scope grant on some
// non-Application resource with this exact ID could reach policy
// evaluation. vslice.GetApplicationStatus's own Handler already
// independently rejects a wrong-kind resource, but this route should fail
// the same way every other kind-scoped route does (defense-in-depth,
// consistency with invokeGenericHandler's own guard).
func TestGetApplicationStatusHandler_RejectsWrongKind(t *testing.T) {
	server, repo := newTestServerForResources(t)
	defer server.Close()

	ownerID := uuid.New()
	owner := identity.Identity{UserID: &ownerID}
	orgID := uuid.New()
	if _, err := policy.GrantRoleAssignment(context.Background(), repo, orgID, owner, policy.RoleOrganizationOwner, policy.ScopeOrganization, orgID); err != nil {
		t.Fatalf("GrantRoleAssignment: %v", err)
	}

	// A resource that is NOT an Application, but whose ID we'll ask
	// /applications/{id}/status about.
	notAnApp, err := repo.Create(context.Background(), resource.CreateInput{
		Kind: "Secret", OrganizationID: orgID, Name: "not-an-app",
		ManagementMode: resource.ManagementModePlatformManaged,
		OwnerID:        ownerID, CreatedBy: ownerID,
		Spec:          []byte(`{}`),
		InitialStatus: resource.Status{Phase: resource.PhaseActive, DriftStatus: resource.DriftStatusUnknown},
	})
	if err != nil {
		t.Fatalf("create non-Application resource: %v", err)
	}

	req, _ := http.NewRequest(http.MethodGet, server.URL+"/v1/applications/"+notAnApp.Metadata.ResourceID.String()+"/status", nil)
	req.Header.Set(identity.DebugUserIDHeader, ownerID.String())
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("GetApplicationStatus against a non-Application resource: status = %d, want 404 RESOURCE_NOT_FOUND", resp.StatusCode)
	}
}

// TestGetApplicationStatusHandler_Succeeds confirms the guard doesn't
// over-reach: a real Application resource must still succeed.
func TestGetApplicationStatusHandler_Succeeds(t *testing.T) {
	server, repo := newTestServerForResources(t)
	defer server.Close()

	ownerID := uuid.New()
	owner := identity.Identity{UserID: &ownerID}
	orgID := uuid.New()
	if _, err := policy.GrantRoleAssignment(context.Background(), repo, orgID, owner, policy.RoleOrganizationOwner, policy.ScopeOrganization, orgID); err != nil {
		t.Fatalf("GrantRoleAssignment: %v", err)
	}

	app, err := repo.Create(context.Background(), resource.CreateInput{
		Kind: vslice.ApplicationKind, OrganizationID: orgID, Name: "my-app",
		ManagementMode: resource.ManagementModePlatformManaged,
		OwnerID:        ownerID, CreatedBy: ownerID,
		Spec:          []byte(`{}`),
		InitialStatus: resource.Status{Phase: resource.PhaseActive, DriftStatus: resource.DriftStatusUnknown},
	})
	if err != nil {
		t.Fatalf("create Application resource: %v", err)
	}

	req, _ := http.NewRequest(http.MethodGet, server.URL+"/v1/applications/"+app.Metadata.ResourceID.String()+"/status", nil)
	req.Header.Set(identity.DebugUserIDHeader, ownerID.String())
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GetApplicationStatus against a real Application: status = %d, want 200", resp.StatusCode)
	}
}

// fakeIdempotencyStore is an in-memory idempotency.Store for unit tests —
// like idempotency itself, its only real implementation is Postgres-backed
// (integration-tag tests only).
type fakeIdempotencyStore struct {
	mu   sync.Mutex
	data map[string]struct {
		status int
		body   []byte
	}
}

func newFakeIdempotencyStore() *fakeIdempotencyStore {
	return &fakeIdempotencyStore{data: make(map[string]struct {
		status int
		body   []byte
	})}
}

func (f *fakeIdempotencyStore) recordKey(key, actionType string, callerSubjectID, organizationID, targetResourceID uuid.UUID) string {
	return key + "|" + actionType + "|" + callerSubjectID.String() + "|" + organizationID.String() + "|" + targetResourceID.String()
}

func (f *fakeIdempotencyStore) Lookup(ctx context.Context, key, actionType string, callerSubjectID, organizationID, targetResourceID uuid.UUID) (int, []byte, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	rec, ok := f.data[f.recordKey(key, actionType, callerSubjectID, organizationID, targetResourceID)]
	if !ok {
		return 0, nil, false, nil
	}
	return rec.status, rec.body, true, nil
}

func (f *fakeIdempotencyStore) Store(ctx context.Context, key, actionType string, callerSubjectID, organizationID, targetResourceID uuid.UUID, statusCode int, body []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.data[f.recordKey(key, actionType, callerSubjectID, organizationID, targetResourceID)] = struct {
		status int
		body   []byte
	}{statusCode, body}
	return nil
}

// TestInvokeAndRespond_DoesNotCacheServerErrors is the regression test for
// the code-review finding that invokeAndRespond stored an idempotency
// record for every response, including 5xx ones — a transient server error
// would then be permanently replayed for every future request carrying the
// same Idempotency-Key, instead of allowing a legitimate retry to
// re-attempt the action. Registers an action whose Handler fails with a
// generic (unmapped) error, mapping to 500 INTERNAL, and confirms a second
// request with the same key re-executes the Handler rather than replaying
// the cached 500.
func TestInvokeAndRespond_DoesNotCacheServerErrors(t *testing.T) {
	repo := resourcetest.New()
	reg := action.NewCatalog()
	ops := operation.NewTracker(repo)
	pol := policy.NewEngine(repo)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	var calls int
	var mu sync.Mutex
	if err := reg.Register(action.Definition{
		ActionType: "AlwaysServerError", RiskTier: action.RiskTierLow, AIPolicy: action.AIPolicyAutoAllowed,
		// TargetKinds must include Organization — invokeGenericHandler
		// rejects (404 ACTION_NOT_FOUND) before dispatch if the invoked
		// action's TargetKinds doesn't include the URL-resolved resource
		// kind (a prior security-review finding, unrelated to this test).
		TargetKinds: []resource.Kind{resourcemanager.OrganizationKind},
		Handler: func(ctx context.Context, inv action.Invocation) (action.HandlerResult, error) {
			mu.Lock()
			calls++
			mu.Unlock()
			return action.HandlerResult{}, errors.New("boom: unmapped internal failure")
		},
	}); err != nil {
		t.Fatalf("Register: %v", err)
	}

	idemStore := newFakeIdempotencyStore()
	disp := dispatcher.New(reg, pol, ops, noopAuditRepo{}, eventbus.NoopPublisher{}, logger)
	server := NewServer(disp, reg, ops, pol, repo, identity.InsecureDevResolver{}, idemStore, logger)
	httpServer := httptest.NewServer(server.Mux())
	defer httpServer.Close()

	callerID := uuid.New()
	caller := identity.Identity{UserID: &callerID}
	orgID := uuid.New()
	if _, err := policy.GrantRoleAssignment(context.Background(), repo, orgID, caller, policy.RoleOrganizationOwner, policy.ScopeOrganization, orgID); err != nil {
		t.Fatalf("GrantRoleAssignment: %v", err)
	}
	// invokeGenericHandler fetches the URL's {resourceId} and checks its
	// Kind, so a real Organization resource with this exact ID must exist.
	org, err := repo.Create(context.Background(), resource.CreateInput{
		ResourceID: &orgID, Kind: resourcemanager.OrganizationKind, OrganizationID: orgID, Name: "test-org",
		ManagementMode: resource.ManagementModePlatformManaged,
		OwnerID:        callerID, CreatedBy: callerID,
		Spec:          []byte(`{}`),
		InitialStatus: resource.Status{Phase: resource.PhaseActive, DriftStatus: resource.DriftStatusUnknown},
	})
	if err != nil {
		t.Fatalf("create Organization resource: %v", err)
	}
	ifMatch := strconv.FormatInt(org.Metadata.ResourceVersion, 10)

	doInvoke := func() int {
		req, _ := http.NewRequest(http.MethodPost, httpServer.URL+"/v1/organizations/"+orgID.String()+"/actions/AlwaysServerError", nil)
		req.Header.Set(identity.DebugUserIDHeader, callerID.String())
		req.Header.Set("If-Match", ifMatch)
		req.Header.Set("Idempotency-Key", "same-key-every-time")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("request: %v", err)
		}
		defer resp.Body.Close()
		return resp.StatusCode
	}

	first := doInvoke()
	if first != http.StatusInternalServerError {
		t.Fatalf("first invoke: status = %d, want 500", first)
	}
	second := doInvoke()
	if second != http.StatusInternalServerError {
		t.Fatalf("second invoke: status = %d, want 500", second)
	}

	mu.Lock()
	got := calls
	mu.Unlock()
	if got != 2 {
		t.Fatalf("Handler called %d times, want 2 (the second request must re-execute, not replay a cached 500)", got)
	}
}
