package directory

import (
	"errors"
	"fmt"

	"github.com/RenatoValentim/meet-flow/internal/identity"
)

func holdFailure(err error) error {
	if errors.Is(err, identity.ErrNotFound) {
		return ErrHoldUnavailable
	}
	return fmt.Errorf("admin recovery hold: %w", err)
}
