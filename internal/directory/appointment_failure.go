package directory

import (
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/RenatoValentim/meet-flow/internal/identity"
)

func appointmentFailure(err error) error {
	if errors.Is(err, identity.ErrNotFound) {
		return ErrAppointmentUnavailable
	}
	return fmt.Errorf("admin appointment: %w", err)
}

func isCanonical(raw string) bool {
	parsed, err := uuid.Parse(raw)
	return err == nil && parsed.String() == raw
}
