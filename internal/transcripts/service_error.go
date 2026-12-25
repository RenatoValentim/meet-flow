package transcripts

import (
	"context"
	"errors"
)

const (
	codeTimeout    = "timeout"
	codeUnexpected = "unexpected"
)

// ServiceError is a failure of the speech service. Code names it and never carries what the service
// answered, which may hold what was said in a meeting (threat AUD-7). Permanent tells that the same job
// would fail again, so it is not worth another attempt.
type ServiceError struct {
	Code      string
	Permanent bool
}

// Error returns the code of the failure.
func (e ServiceError) Error() string {
	return "speech service failed: " + e.Code
}

func withoutContent(err error) error {
	var named ServiceError
	switch {
	case errors.As(err, &named):
		return named
	case errors.Is(err, context.DeadlineExceeded):
		return ServiceError{Code: codeTimeout}
	default:
		return ServiceError{Code: codeUnexpected}
	}
}
