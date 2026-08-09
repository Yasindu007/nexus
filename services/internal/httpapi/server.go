package httpapi

import (
	"log/slog"
	"net/http"

	"github.com/nexus-cloud-platform/nexus/internal/action"
	"github.com/nexus-cloud-platform/nexus/internal/dispatcher"
	"github.com/nexus-cloud-platform/nexus/internal/idempotency"
	"github.com/nexus-cloud-platform/nexus/internal/identity"
	"github.com/nexus-cloud-platform/nexus/internal/operation"
	"github.com/nexus-cloud-platform/nexus/internal/policy"
	"github.com/nexus-cloud-platform/nexus/internal/resource"
	"github.com/nexus-cloud-platform/nexus/internal/resourcemanager"
	"github.com/nexus-cloud-platform/nexus/internal/vslice"
)

// resourceTypeKinds maps the URL's {resourceType} collection segment to a
// resource.Kind — used only to resolve which Kind a path parameter refers to
// (for org/existence lookups) and never to decide dispatch behavior, which
// is always keyed by actionType.
var resourceTypeKinds = map[string]resource.Kind{
	"organizations":       resourcemanager.OrganizationKind,
	"projects":            resourcemanager.ProjectKind,
	"environments":        resourcemanager.EnvironmentKind,
	"applications":        vslice.ApplicationKind,
	"databases":           resourcemanager.DatabaseKind,
	"configuration-packs": vslice.ConfigurationPackKind,
	"secrets":             vslice.SecretKind,
	"operations":          operation.Kind,
}

// Server holds every dependency httpapi's handlers need.
type Server struct {
	dispatcher  *dispatcher.Dispatcher
	actions     *action.Catalog
	ops         *operation.Tracker
	policy      *policy.Engine
	resources   resource.Repository
	identity    identity.Resolver
	idempotency idempotency.Store
	logger      *slog.Logger
}

// NewServer returns a Server wired to the given subsystems. policy is used
// directly by routes that bypass dispatcher.Dispatcher (GetOperation) but
// still must authorize the caller against the target Resource's scope —
// being a read-only Query exempts a route from audit logging, not from
// authorization (security-review finding, Control Plane step).
func NewServer(
	disp *dispatcher.Dispatcher,
	actions *action.Catalog,
	ops *operation.Tracker,
	pol *policy.Engine,
	resources resource.Repository,
	idResolver identity.Resolver,
	idem idempotency.Store,
	logger *slog.Logger,
) *Server {
	return &Server{
		dispatcher: disp, actions: actions, ops: ops, policy: pol, resources: resources,
		identity: idResolver, idempotency: idem, logger: logger,
	}
}

// Mux builds the routing table (API Standards §1). Every route is under
// /v1, per API Standards §8's URL-version-prefix convention — independent of
// Action Definition versioning (e.g. DeployApplication.v2), which is a
// separate axis handled inside action.Catalog, not in the URL.
func (s *Server) Mux() *http.ServeMux {
	mux := http.NewServeMux()

	mux.HandleFunc("POST /v1/organizations", s.createOrganizationHandler)
	mux.HandleFunc("POST /v1/organizations/{organizationId}/projects", s.creationSugarHandler("CreateProject"))
	mux.HandleFunc("POST /v1/organizations/{organizationId}/environments", s.creationSugarHandler("CreateEnvironment"))
	mux.HandleFunc("POST /v1/organizations/{organizationId}/applications", s.creationSugarHandler("DeployApplication"))
	mux.HandleFunc("POST /v1/organizations/{organizationId}/databases", s.creationSugarHandler("CreateDatabase"))
	mux.HandleFunc("POST /v1/organizations/{organizationId}/configuration-packs", s.creationSugarHandler("CreateConfigurationPack"))
	mux.HandleFunc("POST /v1/organizations/{organizationId}/secrets", s.creationSugarHandler("CreateSecret"))

	mux.HandleFunc("GET /v1/applications/{applicationId}/status", s.getApplicationStatusHandler)

	mux.HandleFunc("POST /v1/{resourceType}/{resourceId}/actions/{actionType}", s.invokeGenericHandler)

	mux.HandleFunc("GET /v1/actions", s.listActionsHandler)
	mux.HandleFunc("GET /v1/actions/{actionType}", s.describeActionHandler)

	mux.HandleFunc("GET /v1/operations/{operationId}", s.getOperationHandler)

	return mux
}
