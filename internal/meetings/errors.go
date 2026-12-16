package meetings

import (
	"errors"
	"fmt"
)

var (
	// ErrAccessDenied means the caller may not create a meeting in the Department.
	ErrAccessDenied = errors.New("access denied")
	// ErrEditDenied means the caller is neither a Department Manager of the meeting's Department nor its
	// Meeting Organizer still holding a Department Manager or Collaborator Assignment there.
	ErrEditDenied = errors.New("edit denied")
	// ErrCancelDenied means the caller may not cancel the meeting, for the reasons of ErrEditDenied.
	ErrCancelDenied = errors.New("cancel denied")
	// ErrParticipantsDenied means the caller may not add or remove participants of the meeting, for the
	// reasons of ErrEditDenied.
	ErrParticipantsDenied = errors.New("participants denied")
	// ErrMeetingNotFound means the meeting does not exist or the caller may not read it. Both look the
	// same on purpose.
	ErrMeetingNotFound = errors.New("meeting not found")
	// ErrInvalidTitle means the title is empty or longer than 200 characters.
	ErrInvalidTitle = errors.New("invalid meeting title")
	// ErrInvalidAgenda means the agenda is longer than 10,000 characters.
	ErrInvalidAgenda = errors.New("invalid meeting agenda")
	// ErrMeetingCancelled means the meeting was cancelled and accepts no change.
	ErrMeetingCancelled = errors.New("meeting cancelled")
	// ErrInvalidParticipant means the participant is neither a Membership nor a name of up to 200
	// characters with an optional role of up to 200.
	ErrInvalidParticipant = errors.New("invalid participant")
	// ErrParticipantNotFound means the Membership is not an active Membership of the Organization. It
	// looks the same whether it does not exist, is inactive, or belongs to another Organization.
	ErrParticipantNotFound = errors.New("participant not found")
	// ErrParticipantNotListed means the meeting has no participant with that identifier.
	ErrParticipantNotListed = errors.New("participant not listed")
	// ErrParticipantRecorded means the participant was marked present when recording started, so the
	// record keeps them.
	ErrParticipantRecorded = errors.New("participant was marked present")
	// ErrTooManyParticipants means the meeting holds 100 participants already.
	ErrTooManyParticipants = errors.New("too many participants")
	// ErrInvalidNotice means the Recording Notice is empty or longer than 20,000 characters.
	ErrInvalidNotice = errors.New("invalid recording notice")
	// ErrNoticeAccessDenied means the caller cannot create meetings in the Organization, so the
	// Recording Notice is not theirs to read.
	ErrNoticeAccessDenied = errors.New("recording notice access denied")
	// ErrNoticeNotFound means neither the Organization nor the platform has published a Recording Notice.
	ErrNoticeNotFound = errors.New("recording notice not found")
	// ErrStartDenied means the caller is not the Meeting Organizer, or no longer holds a Department
	// Manager or Collaborator Assignment in the meeting's Department.
	ErrStartDenied = errors.New("start denied")
	// ErrPauseDenied means the caller is not the Meeting Organizer, or no longer holds a Department
	// Manager or Collaborator Assignment in the meeting's Department.
	ErrPauseDenied = errors.New("pause denied")
	// ErrResumeDenied means the caller may not resume the recording, for the reasons of ErrPauseDenied.
	ErrResumeDenied = errors.New("resume denied")
	// ErrTakeOverDenied means the caller may not continue the recording on another device, for the
	// reasons of ErrPauseDenied.
	ErrTakeOverDenied = errors.New("take over denied")
	// ErrMeetingNotRecording means the meeting is not Recording, so it cannot be paused. It is always
	// wrapped in a StateRefusal that names the current state.
	ErrMeetingNotRecording = errors.New("meeting not recording")
	// ErrMeetingNotPaused means the meeting is not Paused, so it cannot be resumed. It is always wrapped
	// in a StateRefusal that names the current state.
	ErrMeetingNotPaused = errors.New("meeting not paused")
	// ErrMeetingNotScheduled means recording already started, or the meeting is no longer Scheduled.
	ErrMeetingNotScheduled = errors.New("meeting not scheduled")
	// ErrNoticeNotConfirmed means the Meeting Organizer did not confirm a Recording Notice.
	ErrNoticeNotConfirmed = errors.New("recording notice not confirmed")
	// ErrNoticeSuperseded means the confirmed Recording Notice is not the one in effect any more.
	ErrNoticeSuperseded = errors.New("recording notice superseded")
	// ErrPresentUnknown means an identifier marked as present is not the identifier of a participant of
	// the meeting.
	ErrPresentUnknown = errors.New("present identifier is not a participant of the meeting")
	// ErrTooManyPresent means more than MaxParticipants people were marked as present.
	ErrTooManyPresent = errors.New("too many people marked as present")
	// ErrDepartmentInactive means the Department is inactive and takes no new meetings.
	ErrDepartmentInactive = errors.New("department inactive")
)

// StateRefusal is a refusal because the meeting is in a state that does not accept the action. Current
// is the state the meeting was in. It unwraps to Refusal.
type StateRefusal struct {
	Refusal error
	Current Status
}

// Error describes the refusal and the state that caused it.
func (r StateRefusal) Error() string {
	return fmt.Sprintf("%v: meeting is %s", r.Refusal, r.Current)
}

// Unwrap returns the sentinel error of the refusal.
func (r StateRefusal) Unwrap() error { return r.Refusal }
