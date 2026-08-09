package httpapi

import (
	"net/http"
	"testing"

	"github.com/nexus-cloud-platform/nexus/internal/resource"
)

// TestMapError_ResourceInvalidInput is the regression test for the
// code-review finding that mapError had no case for resource.ErrInvalidInput
// (a business-rule validation failure from a synchronous Handler, distinct
// from dispatcher.ErrInvalidInput's schema-level check) — dispatcher.go's
// errorCodeFor already labeled it INVALID_INPUT for the audit record, but
// mapError fell through to the default 500 INTERNAL for the actual client
// response, an asymmetry between what got audited and what the caller saw.
func TestMapError_ResourceInvalidInput(t *testing.T) {
	status, code, _ := mapError(resource.ErrInvalidInput)
	if status != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", status, http.StatusBadRequest)
	}
	if code != "INVALID_INPUT" {
		t.Errorf("code = %q, want %q", code, "INVALID_INPUT")
	}
}
