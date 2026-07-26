package httpapi

import (
	"net/http"

	"github.com/nexus-cloud-platform/nexus/internal/identity"
)

// resolveIdentity resolves the caller identity for r, writing an
// UNAUTHENTICATED error response and returning ok=false if resolution fails.
func (s *Server) resolveIdentity(w http.ResponseWriter, r *http.Request) (identity.Identity, bool) {
	caller, err := s.identity.Resolve(r.Context(), r)
	if err != nil {
		status, code, details := mapError(err)
		writeErrorResponse(w, status, code, err.Error(), "", details)
		return identity.Identity{}, false
	}
	return caller, true
}
