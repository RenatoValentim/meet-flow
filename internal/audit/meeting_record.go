package audit

// ActionMeetingParticipantAdded is a participant added to a meeting after recording started.
const ActionMeetingParticipantAdded Action = "meeting_participant_added"

// MeetingRecord is an Audit Record about one meeting. It names the meeting by identifier and the
// changed fields by name, and never carries what the fields contain.
type MeetingRecord struct {
	Record
	MeetingID string
	Fields    []string
}
