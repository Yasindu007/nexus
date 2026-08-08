package dispatcher

import "errors"

// These sentinel errors map to API Standards §3's error table in
// internal/httpapi — kept in this package (not httpapi) so unit tests can
// assert against them directly via errors.Is without importing the HTTP
// layer.
//
// "Action not cancellable" is deliberately not one of these: it lives as
// operation.ErrNotCancellable instead, since that's an Operation Tracker
// concept (Operation.Spec.Cancellable), not a Dispatcher one — cpactions'
// CancelOperation handler can return it without needing to import
// dispatcher, and httpapi's error-mapping table checks for it alongside
// these.
var (
	ErrActionNotFound = errors.New("dispatcher: action not found") // -> 404 ACTION_NOT_FOUND
	ErrInvalidInput   = errors.New("dispatcher: invalid input")    // -> 400 INVALID_INPUT
	ErrPolicyDenied   = errors.New("dispatcher: policy denied")    // -> 403 POLICY_DENIED

	// ErrPreconditionRequired indicates a mutating action targeting an
	// existing Resource was invoked with no If-Match header (API Standards
	// §4: "must supply the resourceVersion it last read, via an If-Match
	// header"). Maps to the same 409 RESOURCE_VERSION_CONFLICT wire code as
	// resource.ErrVersionConflict (API Standards names no separate code for
	// "no version supplied" vs. "wrong version supplied", and the correct
	// client remediation is identical either way: re-read the resource,
	// retry with the current version) — kept as a distinct Go sentinel so
	// server-side logs/errors.Is checks can still tell the two apart.
	// code-review finding: without this, every mutating call missing
	// If-Match silently defaulted to ExpectedVersion 0, which fails CAS
	// against any real resource (created at version 1) with a
	// RESOURCE_VERSION_CONFLICT that looks identical to a genuine
	// concurrent-write conflict, rather than the actual problem (the header
	// was never sent).
	ErrPreconditionRequired = errors.New("dispatcher: If-Match header required")
)

// InvalidInputDetail is one field-level validation failure.
type InvalidInputDetail struct {
	Field string
	Issue string
}

// ErrInvalidInputDetailed wraps ErrInvalidInput with field-level detail for
// API Standards §3's error envelope ("details": [{"field", "issue"}]).
type ErrInvalidInputDetailed struct {
	Details []InvalidInputDetail
	err     error
}

func newInvalidInputError(details []InvalidInputDetail) error {
	return &ErrInvalidInputDetailed{Details: details, err: ErrInvalidInput}
}

func (e *ErrInvalidInputDetailed) Error() string { return e.err.Error() }
func (e *ErrInvalidInputDetailed) Unwrap() error { return e.err }
