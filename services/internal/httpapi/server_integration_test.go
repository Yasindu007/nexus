//go:build integration

package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/nexus-cloud-platform/nexus/internal/action"
	auditpg "github.com/nexus-cloud-platform/nexus/internal/audit/postgres"
	"github.com/nexus-cloud-platform/nexus/internal/cpactions"
	"github.com/nexus-cloud-platform/nexus/internal/dispatcher"
	"github.com/nexus-cloud-platform/nexus/internal/eventbus"
	idempotencypg "github.com/nexus-cloud-platform/nexus/internal/idempotency/postgres"
	"github.com/nexus-cloud-platform/nexus/internal/identity"
	"github.com/nexus-cloud-platform/nexus/internal/operation"
	outboxpg "github.com/nexus-cloud-platform/nexus/internal/outbox/postgres"
	"github.com/nexus-cloud-platform/nexus/internal/policy"
	"github.com/nexus-cloud-platform/nexus/internal/resource/postgres"
	"github.com/nexus-cloud-platform/nexus/internal/resourcemanager"
	"github.com/nexus-cloud-platform/nexus/internal/vslice"
)

// newTestPool mirrors internal/resource/postgres/testhelpers.go's helper —
// duplicated per package rather than shared, matching the convention already
// established by internal/audit/postgres/testhelpers.go.
func newTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()

	container, err := tcpostgres.Run(ctx, "postgres:16",
		tcpostgres.WithDatabase("nexus_test"),
		tcpostgres.WithUsername("nexus"),
		tcpostgres.WithPassword("nexus"),
		tcpostgres.BasicWaitStrategies(),
	)
	if err != nil {
		t.Fatalf("start postgres container: %v", err)
	}
	t.Cleanup(func() {
		if err := container.Terminate(context.Background()); err != nil {
			t.Logf("terminate postgres container: %v", err)
		}
	})

	dsn, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatalf("get connection string: %v", err)
	}

	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("could not determine test file path")
	}
	migrationsDir := filepath.Join(filepath.Dir(thisFile), "..", "..", "db", "migrations")
	sourceURL := "file://" + filepath.ToSlash(migrationsDir)

	m, err := migrate.New(sourceURL, dsn)
	if err != nil {
		t.Fatalf("create migrator: %v", err)
	}
	defer m.Close()
	if err := m.Up(); err != nil && err != migrate.ErrNoChange {
		t.Fatalf("run migrations: %v", err)
	}

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect pool: %v", err)
	}
	t.Cleanup(pool.Close)

	return pool
}

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	pool := newTestPool(t)

	resources := postgres.New(pool)
	auditLog := auditpg.New(pool)
	idemStore := idempotencypg.New(pool)

	reg := action.NewCatalog()
	ops := operation.NewTracker(resources)
	if err := cpactions.RegisterAll(reg, ops); err != nil {
		t.Fatalf("cpactions.RegisterAll: %v", err)
	}
	if err := vslice.RegisterAll(reg, resources); err != nil {
		t.Fatalf("vslice.RegisterAll: %v", err)
	}
	mgr := resourcemanager.NewManager(resources, outboxpg.NewWriter())
	if err := resourcemanager.RegisterAll(reg, mgr, resources, resourcemanager.NewDefaultSpecRegistry(resources), resourcemanager.NewNoProviderResolver()); err != nil {
		t.Fatalf("resourcemanager.RegisterAll: %v", err)
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	polEngine := policy.NewEngine(resources)
	disp := dispatcher.New(reg, polEngine, ops, auditLog, eventbus.NoopPublisher{}, logger)

	server := NewServer(disp, reg, ops, polEngine, resources, identity.InsecureDevResolver{}, idemStore, logger)
	return httptest.NewServer(server.Mux())
}

func doJSON(t *testing.T, method, url string, userID uuid.UUID, body any) (int, map[string]any) {
	t.Helper()
	var reader io.Reader = bytes.NewReader(nil)
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal request body: %v", err)
		}
		reader = bytes.NewReader(b)
	}

	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	req.Header.Set(identity.DebugUserIDHeader, userID.String())
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
	defer resp.Body.Close()

	var parsed map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		t.Fatalf("decode response body: %v", err)
	}
	return resp.StatusCode, parsed
}

func TestVerticalSlice_EndToEnd(t *testing.T) {
	server := newTestServer(t)
	defer server.Close()

	userA := uuid.New()

	// 1. Create Organization (RBAC bootstrap).
	status, body := doJSON(t, http.MethodPost, server.URL+"/v1/organizations", userA, map[string]string{"name": "acme"})
	if status != http.StatusOK {
		t.Fatalf("CreateOrganization: status = %d, body = %+v", status, body)
	}
	orgID := body["data"].(map[string]any)["resourceId"].(string)

	// 2. Create Project.
	status, body = doJSON(t, http.MethodPost, fmt.Sprintf("%s/v1/organizations/%s/projects", server.URL, orgID), userA, map[string]string{"name": "web"})
	if status != http.StatusOK {
		t.Fatalf("CreateProject: status = %d, body = %+v", status, body)
	}
	projectID := body["data"].(map[string]any)["resourceId"].(string)

	// 3. Create Environment, parented to the real Project above (resourcemanager.
	// CreateEnvironment validates projectId exists/belongs to this org — a
	// throwaway random UUID here would now correctly 400 INVALID_INPUT).
	status, body = doJSON(t, http.MethodPost, fmt.Sprintf("%s/v1/organizations/%s/environments", server.URL, orgID), userA,
		map[string]string{"name": "prod", "projectId": projectID})
	if status != http.StatusOK {
		t.Fatalf("CreateEnvironment: status = %d, body = %+v", status, body)
	}

	// 3b. CreateEnvironment with a nonexistent projectId is correctly rejected.
	status, body = doJSON(t, http.MethodPost, fmt.Sprintf("%s/v1/organizations/%s/environments", server.URL, orgID), userA,
		map[string]string{"name": "staging", "projectId": uuid.New().String()})
	if status != http.StatusBadRequest {
		t.Fatalf("CreateEnvironment with nonexistent projectId: status = %d, body = %+v, want 400", status, body)
	}
	if code, _ := body["error"].(map[string]any)["code"].(string); code != "INVALID_INPUT" {
		t.Fatalf("CreateEnvironment with nonexistent projectId: error code = %q, want INVALID_INPUT", code)
	}

	// 3c. CreateEnvironment with a projectId that belongs to a *different*
	// Organization is also correctly rejected, not silently adopted.
	status, body = doJSON(t, http.MethodPost, server.URL+"/v1/organizations", userA, map[string]string{"name": "other-org"})
	if status != http.StatusOK {
		t.Fatalf("CreateOrganization (other org): status = %d, body = %+v", status, body)
	}
	otherOrgID := body["data"].(map[string]any)["resourceId"].(string)
	status, body = doJSON(t, http.MethodPost, fmt.Sprintf("%s/v1/organizations/%s/projects", server.URL, otherOrgID), userA, map[string]string{"name": "other-web"})
	if status != http.StatusOK {
		t.Fatalf("CreateProject (other org): status = %d, body = %+v", status, body)
	}
	otherProjectID := body["data"].(map[string]any)["resourceId"].(string)
	status, body = doJSON(t, http.MethodPost, fmt.Sprintf("%s/v1/organizations/%s/environments", server.URL, orgID), userA,
		map[string]string{"name": "cross-org", "projectId": otherProjectID})
	if status != http.StatusBadRequest {
		t.Fatalf("CreateEnvironment with cross-org projectId: status = %d, body = %+v, want 400", status, body)
	}
	if code, _ := body["error"].(map[string]any)["code"].(string); code != "INVALID_INPUT" {
		t.Fatalf("CreateEnvironment with cross-org projectId: error code = %q, want INVALID_INPUT", code)
	}

	// 4. Deploy Application (long-running).
	status, body = doJSON(t, http.MethodPost, fmt.Sprintf("%s/v1/organizations/%s/applications", server.URL, orgID), userA,
		map[string]any{"name": "api", "source": map[string]string{"repo": "https://example.com/repo.git", "ref": "main"}})
	if status != http.StatusAccepted {
		t.Fatalf("DeployApplication: status = %d, body = %+v", status, body)
	}
	data := body["data"].(map[string]any)
	operationID := data["operationId"].(string)
	if data["phase"] != "Pending" {
		t.Errorf("initial phase = %v, want Pending", data["phase"])
	}

	// 5. Poll GetOperation until terminal.
	deadline := time.Now().Add(5 * time.Second)
	var finalPhase string
	for time.Now().Before(deadline) {
		status, body = doJSON(t, http.MethodGet, server.URL+"/v1/operations/"+operationID, userA, nil)
		if status != http.StatusOK {
			t.Fatalf("GetOperation: status = %d, body = %+v", status, body)
		}
		finalPhase = body["data"].(map[string]any)["phase"].(string)
		if finalPhase == "Succeeded" || finalPhase == "Failed" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if finalPhase != "Succeeded" {
		t.Fatalf("Operation did not reach Succeeded in time, last phase: %s", finalPhase)
	}

	// 6. RBAC-deny path: a different identity (no RoleAssignment) may not
	// create a Project in org A's scope.
	userB := uuid.New()
	status, body = doJSON(t, http.MethodPost, fmt.Sprintf("%s/v1/organizations/%s/projects", server.URL, orgID), userB, map[string]string{"name": "intruder"})
	if status != http.StatusForbidden {
		t.Fatalf("expected 403 for unauthorized caller, got %d, body = %+v", status, body)
	}
	if errBody, ok := body["error"].(map[string]any); !ok || errBody["code"] != "POLICY_DENIED" {
		t.Fatalf("expected POLICY_DENIED error code, got %+v", body)
	}
}
