package resource

import (
	"errors"
	"fmt"

	"github.com/google/uuid"
)

// ErrNotFound indicates no Resource exists with the given ResourceID.
var ErrNotFound = errors.New("resource: not found")

// ErrInvalidInput indicates a CreateInput/UpdateInput failed the envelope's
// own structural validation (§2.1, §8) — e.g. a missing Kind/Name/
// OrganizationID or an unrecognized ManagementMode. Use errors.Is against
// this sentinel; the message carries the specific field.
var ErrInvalidInput = errors.New("resource: invalid input")

// ErrNameConflict indicates another non-deleted Resource already has the same
// (OrganizationID, Kind, Name). This is the coarsest safe default this
// generic layer can enforce, since §2.1 has no generic parentId field finer
// than OrganizationID — logged as a known gap in IMPLEMENTATION_NOTES.md
// rather than resolved by inventing a field the binding spec doesn't have.
var ErrNameConflict = errors.New("resource: name conflict")

// ErrResourceIDConflict indicates a caller-supplied CreateInput.ResourceID
// (used only by self-referential kinds, e.g. Organization) collides with an
// existing Resource's ID — distinct from ErrNameConflict, which is about the
// (OrganizationID, Kind, Name) index, not the primary key.
var ErrResourceIDConflict = errors.New("resource: resourceId conflict")

// ErrImmutableFieldChanged indicates an attempt to change a field §8 marks
// immutable after creation. CreateInput/UpdateInput's shapes already make
// this structurally impossible for Metadata's own immutable fields; this
// error is for higher layers (e.g. Resource Manager, Step 5) validating
// kind-specific immutability rules inside Spec.
var ErrImmutableFieldChanged = errors.New("resource: immutable field changed")

// ErrVersionConflict indicates an Update/UpdateStatus/Delete call supplied a
// stale ExpectedVersion — the atomic compare-and-swap affected zero rows
// because another writer already advanced ResourceVersion (API Standards
// §4).
type ErrVersionConflict struct {
	ResourceID uuid.UUID
	Expected   int64
	Actual     int64
}

func (e *ErrVersionConflict) Error() string {
	return fmt.Sprintf("resource: version conflict for %s: expected %d, actual %d", e.ResourceID, e.Expected, e.Actual)
}
