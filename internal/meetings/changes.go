package meetings

import "time"

// Schedule is a new scheduled time. A nil At clears the time.
type Schedule struct {
	At *time.Time
}

// Changes are the edits to a meeting. A nil field is left as it is.
type Changes struct {
	Title    *string
	Agenda   *string
	Schedule *Schedule

	Confidential *bool
}
