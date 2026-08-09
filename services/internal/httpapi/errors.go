package httpapi

import (
	"errors"
	"net/http"

	"github.com/nexus-cloud-platform/nexus/internal/dispatcher"
	"github.com/nexus-cloud-platform/nexus/internal/identity"
	"github.com/nexus-cloud-platform/nexus/internal/operation"
	"github.com/nexus-cloud-platform/nexus/internal/resource"
)

// mapError implements API Standards §3's error table, plus two documented
// fallbacks not in that table: 401 for identity.ErrUnauthenticated (an
// authN, not authZ, concern) and 500 INTERNAL for anything unrecognized.
func mapError(err error) (status int, code string, details []errorDetail) {
	var invalidErr *dispatcher.ErrInvalidInputDetailed
	var verErr *resource.ErrVersionConflict

	switch {
	case errors.As(err, &invalidErr):
		d := make([]errorDetail, 0, len(invalidErr.Details))
		for _, det := range invalidErr.Details {
			d = append(d, errorDetail{Field: det.Field, Issue: det.Issue})
		}
		return http.StatusBadRequest, "INVALID_INPUT", d
	case errors.Is(err, dispatcher.ErrInvalidInput):
		return http.StatusBadRequest, "INVALID_INPUT", nil
	case errors.Is(err, resource.ErrInvalidInput):
		// Distinct sentinel from dispatcher.ErrInvalidInput above (a
		// business-rule validation failure from a synchronous Handler, not
		// the schema-level check dispatcher.Invoke does before dispatch)
		// but the same wire code — dispatcher.go's errorCodeFor already
		// labels it INVALID_INPUT for the audit record; this case keeps
		// the client-facing response in sync instead of falling through to
		// 500 INTERNAL (code-review finding).
		return http.StatusBadRequest, "INVALID_INPUT", nil
	case errors.Is(err, identity.ErrUnauthenticated):
		return http.StatusUnauthorized, "UNAUTHENTICATED", nil
	case errors.Is(err, dispatcher.ErrPolicyDenied):
		return http.StatusForbidden, "POLICY_DENIED", nil
	case errors.Is(err, dispatcher.ErrActionNotFound):
		return http.StatusNotFound, "ACTION_NOT_FOUND", nil
	case errors.Is(err, resource.ErrNotFound):
		return http.StatusNotFound, "RESOURCE_NOT_FOUND", nil
	case errors.As(err, &verErr):
		return http.StatusConflict, "RESOURCE_VERSION_CONFLICT", nil
	case errors.Is(err, dispatcher.ErrPreconditionRequired):
		// Same wire code as an actual version mismatch above — API
		// Standards names no separate code for "no version supplied" vs.
		// "wrong version supplied", and the client's correct remediation
		// (re-read, retry with the current resourceVersion) is identical
		// either way.
		return http.StatusConflict, "RESOURCE_VERSION_CONFLICT", nil
	case errors.Is(err, operation.ErrNotCancellable), errors.Is(err, operation.ErrAlreadyTerminal):
		return http.StatusUnprocessableEntity, "ACTION_NOT_CANCELLABLE", nil
	default:
		return http.StatusInternalServerError, "INTERNAL", nil
	}
}
