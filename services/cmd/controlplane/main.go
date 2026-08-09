// Command controlplane runs the Platform Control Plane's HTTP surface: the
// Action API, Policy Engine, Operation Tracker, and Audit Log (Control Plane
// Spec §1). This is the first cmd/ entrypoint in this repo.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nexus-cloud-platform/nexus/internal/action"
	auditpg "github.com/nexus-cloud-platform/nexus/internal/audit/postgres"
	"github.com/nexus-cloud-platform/nexus/internal/cpactions"
	"github.com/nexus-cloud-platform/nexus/internal/dispatcher"
	eventbuspg "github.com/nexus-cloud-platform/nexus/internal/eventbus/postgres"
	"github.com/nexus-cloud-platform/nexus/internal/httpapi"
	idempotencypg "github.com/nexus-cloud-platform/nexus/internal/idempotency/postgres"
	"github.com/nexus-cloud-platform/nexus/internal/identity"
	"github.com/nexus-cloud-platform/nexus/internal/operation"
	outboxpg "github.com/nexus-cloud-platform/nexus/internal/outbox/postgres"
	"github.com/nexus-cloud-platform/nexus/internal/policy"
	"github.com/nexus-cloud-platform/nexus/internal/reconcile"
	"github.com/nexus-cloud-platform/nexus/internal/resource/postgres"
	"github.com/nexus-cloud-platform/nexus/internal/resourcemanager"
	"github.com/nexus-cloud-platform/nexus/internal/vslice"
)

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// dbPingTimeout bounds how long startup waits to confirm Postgres is
// actually reachable — pgxpool.New itself never dials, it only validates
// the DSN, so without an explicit Ping the server would start accepting
// HTTP traffic against a database it has never actually verified it can
// reach (code-review finding).
const dbPingTimeout = 10 * time.Second

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	dsn := getenv("DSN", "postgres://nexus:nexus@localhost:55432/nexus?sslmode=disable")
	addr := getenv("NEXUS_HTTP_ADDR", ":8080")
	insecureDevAuth := os.Getenv("NEXUS_INSECURE_DEV_AUTH") == "true"

	// SECURITY: no silent insecure default. Until a real D-017-backed
	// identity.Resolver exists, the only way to run this binary at all is to
	// explicitly opt into the dev-mode bypass — see identity.InsecureDevResolver's
	// doc comment.
	if !insecureDevAuth {
		logger.Error("refusing to start: no identity.Resolver configured and NEXUS_INSECURE_DEV_AUTH is not \"true\"")
		os.Exit(1)
	}
	var idResolver identity.Resolver = identity.InsecureDevResolver{}
	logger.Warn("running with identity.InsecureDevResolver — authentication is completely bypassed; never use this outside development")

	ctx := context.Background()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		logger.Error("failed to connect to postgres", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	pingCtx, pingCancel := context.WithTimeout(ctx, dbPingTimeout)
	defer pingCancel()
	if err := pool.Ping(pingCtx); err != nil {
		logger.Error("postgres is not reachable", "error", err)
		os.Exit(1)
	}

	resources := postgres.New(pool)
	auditLog := auditpg.New(pool)
	idemStore := idempotencypg.New(pool)

	reg := action.NewCatalog()
	ops := operation.NewTracker(resources)

	if err := cpactions.RegisterAll(reg, ops); err != nil {
		logger.Error("failed to register control-plane-native actions", "error", err)
		os.Exit(1)
	}
	if err := vslice.RegisterAll(reg, resources); err != nil {
		logger.Error("failed to register vertical slice actions", "error", err)
		os.Exit(1)
	}
	resourceMgr := resourcemanager.NewManager(resources, outboxpg.NewWriter())
	specs := resourcemanager.NewDefaultSpecRegistry(resources)
	if err := resourcemanager.RegisterAll(reg, resourceMgr, resources, specs, resourcemanager.NewNoProviderResolver()); err != nil {
		logger.Error("failed to register resource manager actions", "error", err)
		os.Exit(1)
	}

	polEngine := policy.NewEngine(resources)
	events := eventbuspg.New(pool)
	disp := dispatcher.New(reg, polEngine, ops, auditLog, events, logger)

	// The reconciliation loop and outbox relay are background processes,
	// independent of the HTTP request/response cycle — bgCtx (not the
	// request-scoped contexts httpServer hands its handlers) is what stops
	// them once main returns. reconcileRegistry starts empty in Step 5: the
	// only kind that would need one (Database) has its Reconciler owned by
	// Workloads/Deployment Engine (RESOURCE_MANAGER.md §9, not built until
	// Step 8), so no Reconciler is registered anywhere yet — matching
	// reconcile.Registry's own documented "unregistered is fine" semantics.
	// The Loop itself still runs (a real, tested mechanism), it just has
	// nothing to do until a later step registers something.
	reconcileRegistry := reconcile.NewRegistry()
	reconcileLoop := reconcile.NewLoop(resources, reconcileRegistry, logger)
	relay := outboxpg.NewRelay(pool, events, logger)

	bgCtx, bgCancel := context.WithCancel(context.Background())
	defer bgCancel()
	go func() {
		if err := reconcileLoop.Run(bgCtx); err != nil && !errors.Is(err, context.Canceled) {
			logger.Error("reconciliation loop exited", "error", err)
		}
	}()
	go func() {
		if err := relay.Run(bgCtx); err != nil && !errors.Is(err, context.Canceled) {
			logger.Error("outbox relay exited", "error", err)
		}
	}()

	server := httpapi.NewServer(disp, reg, ops, polEngine, resources, idResolver, idemStore, logger)

	// Bounded timeouts so a slow or stalled client can't hold a connection
	// open indefinitely (code-review finding) — values are generous enough
	// for the Vertical Slice's synchronous handlers, which all complete
	// near-instantly (internal/vslice's doc.go).
	httpServer := &http.Server{
		Addr:              addr,
		Handler:           server.Mux(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	logger.Info("starting controlplane HTTP server", "addr", addr)
	if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("http server exited", "error", err)
		os.Exit(1)
	}
}
