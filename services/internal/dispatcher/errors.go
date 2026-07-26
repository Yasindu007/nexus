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
