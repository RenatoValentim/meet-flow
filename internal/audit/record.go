// Package audit defines Audit Records: who performed an administrative action, on what, and when.
package audit

import (
	"time"

	"github.com/RenatoValentim/meet-flow/internal/identity"
)

// Action names an administrative action that leaves an Audit Record.
type Action string

// ActionOrganizationCreated is a Platform Admin creating an Organization.
const ActionOrganizationCreated Action = "organization_created"

// ActionOrganizationAdminInvited is a Platform Admin inviting an Organization Admin.
const ActionOrganizationAdminInvited Action = "organization_admin_invited"

// ActionInvitationAccepted is an invited person accepting an Invitation.
const ActionInvitationAccepted Action = "invitation_accepted"

// ChangedField names a field of a record that changed. It is a name, never a value.
type ChangedField string

// FieldNames returns fields as plain names, for adapters that store or present them.
func FieldNames(fields []ChangedField) []string {
	names := make([]string, len(fields))
	for i, field := range fields {
		names[i] = string(field)
	}
	return names
}

// ChangedFieldsOf returns names as ChangedFields, for adapters that read them back.
func ChangedFieldsOf(names []string) []ChangedField {
	fields := make([]ChangedField, len(names))
	for i, name := range names {
		fields[i] = ChangedField(name)
	}
	return fields
}

// Record is an immutable entry made of structured fields only, never of free text. MeetingID and
// ChangedFields are set only by actions on a meeting: the meeting identifier and the names of the
// fields that changed, never their values.
type Record struct {
	ID             string
	Actor          identity.UserID
	Action         Action
	OrganizationID string
	OccurredAt     time.Time
	MeetingID      string
	ChangedFields  []ChangedField
}

// ActionOrganizationSettingsChanged is an Organization Admin changing the Organization's settings.
const ActionOrganizationSettingsChanged Action = "organization_settings_changed"

// ActionDepartmentCreated is an Organization Admin creating a Department.
const ActionDepartmentCreated Action = "department_created"

// ActionDepartmentChanged is an Organization Admin changing a Department.
const ActionDepartmentChanged Action = "department_changed"

// ActionMemberInvited is an Organization Admin inviting a person to a Department.
const ActionMemberInvited Action = "member_invited"

// ActionInvitationRevoked is an Organization Admin revoking a pending Invitation.
const ActionInvitationRevoked Action = "invitation_revoked"

// ActionDepartmentAssignmentChanged is a Membership placed in a Department or given another role there.
const ActionDepartmentAssignmentChanged Action = "department_assignment_changed"

// ActionDepartmentAssignmentRemoved is a Membership removed from a Department.
const ActionDepartmentAssignmentRemoved Action = "department_assignment_removed"

// ActionOrganizationRoleChanged is an Organization Admin granting or removing an Organization role.
const ActionOrganizationRoleChanged Action = "organization_role_changed"

// ActionMembershipSuspended is an Organization Admin suspending a Membership.
const ActionMembershipSuspended Action = "membership_suspended"

// ActionMembershipReactivated is an Organization Admin reactivating a Suspended Membership.
const ActionMembershipReactivated Action = "membership_reactivated"

// ActionMembershipEnded is an Organization Admin ending a Membership.
const ActionMembershipEnded Action = "membership_ended"

// ActionMembershipEndDateSet is an Organization Admin setting or clearing a Membership's end date.
const ActionMembershipEndDateSet Action = "membership_end_date_set"

// ActionDepartmentInactivated is an Organization Admin inactivating a Department.
const ActionDepartmentInactivated Action = "department_inactivated"

// ActionDepartmentReactivated is an Organization Admin reactivating a Department.
const ActionDepartmentReactivated Action = "department_reactivated"

// ActionOrganizationSuspended is a Platform Admin suspending an Organization.
const ActionOrganizationSuspended Action = "organization_suspended"

// ActionOrganizationReactivated is a Platform Admin reactivating a Suspended Organization.
const ActionOrganizationReactivated Action = "organization_reactivated"

// ActionAdminRecoveryHoldStarted is an Organization Admin's powers being withheld after they replaced a
// lost second factor.
const ActionAdminRecoveryHoldStarted Action = "admin_recovery_hold_started"

// ActionAdminRecoveryHoldCancelled is an Admin Recovery Hold cancelled through its link, which
// suspends the held Membership. Its actor is the held User.
const ActionAdminRecoveryHoldCancelled Action = "admin_recovery_hold_cancelled"

// ActionOrganizationAdminLeft is an Organization Admin giving up the role.
const ActionOrganizationAdminLeft Action = "organization_admin_left"

// ActionAdminAppointmentRequested is a Platform Admin recording an Organization Contact's request for
// a new Organization Admin.
const ActionAdminAppointmentRequested Action = "admin_appointment_requested"

// ActionOrganizationContactChangeRequested is a Platform Admin scheduling a new Organization Contact.
const ActionOrganizationContactChangeRequested Action = "organization_contact_change_requested"

// ActionPlatformAdminInvited is a Platform Admin inviting another Platform Admin.
const ActionPlatformAdminInvited Action = "platform_admin_invited"

// ActionPlatformAdminCreated is an invited person becoming a Platform Admin.
const ActionPlatformAdminCreated Action = "platform_admin_created"

// ActionPlatformRecoveryAuthorized is a Platform Admin authorizing another one's lost-factor recovery.
const ActionPlatformRecoveryAuthorized Action = "platform_recovery_authorized"

// ActionUserBlocked is a Platform Admin blocking a User across the platform.
const ActionUserBlocked Action = "user_blocked"

// ActionUserUnblocked is a Platform Admin lifting a User's block.
const ActionUserUnblocked Action = "user_unblocked"

// ActionDefaultRecordingNoticePublished is a Platform Admin publishing a version of the platform's
// default Recording Notice.
const ActionDefaultRecordingNoticePublished Action = "default_recording_notice_published"

// ActionRecordingNoticePublished is an Organization Admin publishing a version of the Organization's
// Recording Notice.
const ActionRecordingNoticePublished Action = "recording_notice_published"

// ActionMeetingChanged is a Meeting Organizer or Department Manager changing a meeting's details.
const ActionMeetingChanged Action = "meeting_changed"

// ActionMeetingCancelled is a Meeting Organizer or Department Manager cancelling a meeting.
const ActionMeetingCancelled Action = "meeting_cancelled"

// ActionRecordingStarted is a Meeting Organizer confirming the Recording Notice and starting the
// recording of a meeting.
const ActionRecordingStarted Action = "recording_started"

// ActionRecordingFinished is a Meeting Organizer or Department Manager finishing the recording of a
// meeting.
const ActionRecordingFinished Action = "recording_finished"

// ActionAudioDiscarded is a Meeting Organizer discarding the audio of a recording before it expired, while it had
// no Transcript to choose about.
const ActionAudioDiscarded Action = "audio_discarded"

// ActionAudioDiscardedTranscriptKept is a Meeting Organizer discarding the audio of a recording and choosing to
// keep its Transcript.
const ActionAudioDiscardedTranscriptKept Action = "audio_discarded_transcript_kept"

// ActionAudioAndTranscriptDiscarded is a Meeting Organizer choosing to discard the audio of a recording and its
// Transcript.
const ActionAudioAndTranscriptDiscarded Action = "audio_and_transcript_discarded"

// ActionRecordingTakenOver is a Meeting Organizer continuing the recording of a meeting from another
// device.
const ActionRecordingTakenOver Action = "recording_taken_over"

// ActionRecordingStoppedAutomatically is the platform finishing the recording of a meeting at its
// deadline, as if its Meeting Organizer finished it. Its actor is the Meeting Organizer.
const ActionRecordingStoppedAutomatically Action = "recording_stopped_automatically"

// ActionAudioExpired is the platform deleting the audio of a meeting when its retention ended. It has no
// actor.
const ActionAudioExpired Action = "audio_expired"

// ActionVoiceNamed is a person saying who a voice of a Transcript is. The record never holds the name.
const ActionVoiceNamed Action = "voice_named"

// ActionVoiceUnnamed is a person taking back who a voice of a Transcript is.
const ActionVoiceUnnamed Action = "voice_unnamed"

// ActionTranscriptCorrected is a person correcting a turn of a Transcript. The record never holds the text.
const ActionTranscriptCorrected Action = "transcript_corrected"

// ActionTranscriptReviewed is a person marking a Transcript as reviewed.
const ActionTranscriptReviewed Action = "transcript_reviewed"

// ActionTranscriptRetried is a person asking the platform to make a failed Transcript again.
const ActionTranscriptRetried Action = "transcript_retried"

// ActionTranscriptReady is the platform storing the Transcript of a meeting. It has no actor.
const ActionTranscriptReady Action = "transcript_ready"
