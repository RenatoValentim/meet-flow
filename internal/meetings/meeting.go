package meetings

import (
	"time"

	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

// MeetingID identifies a meeting. It is a random identifier and never changes.
type MeetingID string

// Status is the lifecycle state of a meeting.
type Status string

// StatusScheduled marks a meeting that was prepared and has not started.
const StatusScheduled Status = "scheduled"

// StatusRecording marks a meeting whose Recording Notice was confirmed and whose recording started.
const StatusRecording Status = "recording"

// StatusPaused marks a meeting whose recording the Meeting Organizer paused. Resuming moves it back to
// Recording.
const StatusPaused Status = "paused"

// StatusCancelled marks a meeting that was cancelled before recording. It stays readable and never
// changes again.
const StatusCancelled Status = "cancelled"

// Meeting is a meeting of one Department. Confidential marks a Confidential Meeting. ScheduledAt is
// nil when no time was set. TimeZone is the Organization time zone in which ScheduledAt is presented.
// CreatedAt is when the meeting was created.
type Meeting struct {
	ID           MeetingID
	Organization organizations.ID
	Department   organizations.DepartmentID
	Organizer    directory.MembershipID
	Title        string
	Agenda       string
	ScheduledAt  *time.Time
	Status       Status
	TimeZone     string
	CreatedAt    time.Time
	Confidential bool
}

// NewMeeting is a meeting ready to be stored. ScheduledAt is in UTC.
type NewMeeting struct {
	ID           MeetingID
	Organization organizations.ID
	Department   organizations.DepartmentID
	Organizer    directory.MembershipID
	Title        string
	Agenda       string
	ScheduledAt  *time.Time
	CreatedAt    time.Time
	Confidential bool
}

// Input is what a Meeting Organizer supplies to create a meeting. Only Title is required. Confidential
// makes it a Confidential Meeting.
type Input struct {
	Department   string
	Title        string
	Agenda       string
	ScheduledAt  *time.Time
	Confidential bool
}
