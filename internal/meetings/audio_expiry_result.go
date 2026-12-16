package meetings

import "github.com/RenatoValentim/meet-flow/internal/organizations"

// ExpiryFailure is the expiry of one meeting's audio that did not complete. The next run retries it.
type ExpiryFailure struct {
	Organization organizations.ID
	Meeting      MeetingID
	Err          error
}

// ExpiryResult tells how many meetings had their audio expired by a run, and which did not complete.
type ExpiryResult struct {
	Expired  int
	Failures []ExpiryFailure
}
