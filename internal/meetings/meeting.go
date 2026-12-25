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

// StatusUploading marks a meeting whose recording was finished while chunks it declared are still to
// arrive. It becomes Recorded when the last of them arrives.
const StatusUploading Status = "uploading"

// StatusRecorded marks a meeting whose recording was finished and whose declared chunks all arrived. It
// stays readable for good; what happens to its audio is told by AudioState.
const StatusRecorded Status = "recorded"

// StatusCancelled marks a meeting that was cancelled before recording. It stays readable and never
// changes again.
const StatusCancelled Status = "cancelled"

func (s Status) hasStartedRecording() bool {
	return s == StatusRecording || s == StatusPaused || s == StatusUploading || s == StatusRecorded
}

// Meeting is a meeting of one Department. Confidential marks a Confidential Meeting. ScheduledAt is
// nil when no time was set. TimeZone is the Organization time zone in which ScheduledAt is presented.
// CreatedAt is when the meeting was created. AudioState is empty until the meeting is Recorded, and
// RecordedAt, when it became Recorded, is nil until then. Recording is set only when a meeting is read or finished, and only once its recording was finished.
// CanDiscardAudio is set only when a meeting is read, and tells whether the reader may discard its audio now.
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
	AudioState   AudioState
	RecordedAt   *time.Time
	Recording    *RecordingSummary

	CanDiscardAudio bool

	RecordingStartedAt *time.Time
}

// RecordingDeadline is when a Recording or Paused meeting stops taking audio: RecordingLimit after its
// recording started, pauses included. It reports false for a meeting in any other state.
func (m Meeting) RecordingDeadline() (time.Time, bool) {
	if m.RecordingStartedAt == nil || (m.Status != StatusRecording && m.Status != StatusPaused) {
		return time.Time{}, false
	}
	return m.RecordingStartedAt.Add(RecordingLimit), true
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
