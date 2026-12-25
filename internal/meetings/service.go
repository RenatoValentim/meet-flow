package meetings

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/google/uuid"

	"github.com/RenatoValentim/meet-flow/internal/organizations"
	"github.com/RenatoValentim/meet-flow/internal/ratelimit"
)

// Clock tells the current time.
type Clock interface {
	Now() time.Time
}

// ActorReader tells what a Membership may do in the active Organization, from its current Department
// Assignments.
type ActorReader interface {
	// MeetingActor returns the Membership, Organization role, and Department roles of member's active
	// Membership. A User without one gets an Actor that holds nothing.
	MeetingActor(ctx context.Context, member organizations.Member) (Actor, error)
}

// Store keeps meetings within the active Organization.
type Store interface {
	// CreateMeeting stores meeting as Scheduled and returns it with the Organization time zone. It
	// returns ErrDepartmentInactive when the Department takes no new meetings.
	CreateMeeting(ctx context.Context, meeting NewMeeting) (Meeting, error)
	// FindMeeting returns ErrMeetingNotFound when the Organization has no such meeting.
	FindMeeting(ctx context.Context, organization organizations.ID, id MeetingID) (Meeting, error)
	// UpdateMeeting changes a Scheduled, Recording, or Paused meeting. Once recording has started it stores
	// update's Audit Record in the same transaction; while Scheduled it stores none. It returns
	// ErrMeetingCancelled when the meeting was cancelled.
	UpdateMeeting(ctx context.Context, update MeetingUpdate) (Meeting, error)
	// CancelMeeting cancels a Scheduled meeting and stores its Audit Record in the same transaction. It
	// returns ErrMeetingCancelled when the meeting was cancelled and ErrMeetingNotScheduled once
	// recording started.
	CancelMeeting(ctx context.Context, cancellation MeetingCancellation) (Meeting, error)
	// ListMeetings returns every meeting of the Organization, in no particular order. The caller keeps
	// only those its Actor may read.
	ListMeetings(ctx context.Context, organization organizations.ID) ([]Meeting, error)
}

// RecordingStore starts, pauses, and resumes the recording of meetings within the active Organization.
type RecordingStore interface {
	// StartRecording records the confirmation of start and moves the meeting from Scheduled to
	// Recording in one transaction, or changes nothing. It returns ErrMeetingNotScheduled when the
	// meeting is not Scheduled, ErrNoticeNotFound when no Recording Notice is in effect,
	// ErrNoticeSuperseded when start.Notice is not the one in effect, and ErrPresentUnknown when someone
	// marked present is not a participant of the meeting. It stores start.Record, the Audit Record of the
	// start, in the same transaction.
	StartRecording(ctx context.Context, start NewRecording) (Confirmation, error)
	// PauseRecording moves the Recording meeting to Paused and opens a pause that starts at
	// pause.At, in one transaction, with no Audit Record. It returns ErrMeetingNotFound, or a
	// StateRefusal of ErrMeetingNotRecording naming the current state.
	PauseRecording(ctx context.Context, pause RecordingTransition) (Meeting, error)
	// ResumeRecording moves the Paused meeting to Recording and closes its open pause at resume.At, in
	// one transaction, with no Audit Record. It returns ErrMeetingNotFound, or a StateRefusal of
	// ErrMeetingNotPaused naming the current state.
	ResumeRecording(ctx context.Context, resume RecordingTransition) (Meeting, error)
	// TakeOverRecording replaces the recording device secret hash of the Recording or Paused meeting with
	// takeover.DeviceSecretHash and stores takeover.Record in the same transaction, or changes nothing.
	// In the same transaction it closes every segment the previous device left open as DeclarationOf
	// declares it, so the chunks still unsent are a gap, and refuses further chunks for those segments.
	// It returns the number of the first segment the new device may use, one above the highest closed
	// segment, or ErrMeetingNotFound, or a StateRefusal of ErrMeetingNotAcceptingAudio naming the current
	// state.
	TakeOverRecording(ctx context.Context, takeover NewTakeover) (int, error)
}

// Dependencies are the collaborators of a Service.
type Dependencies struct {
	Clock      Clock
	Randomness io.Reader
	Actors     ActorReader
	Store      Store
	Roster     ParticipantStore
	Recording  RecordingStore
	Chunks     ChunkStore
	Finishing  FinishStore
	Discarding DiscardStore
	AutoStops  AutoStopStore
	Expiry     ExpiryStore
	Audio      AudioStore
	Sealer     ChunkSealer
	Limits     ratelimit.Store

	// TranscribeRecordings tells whether a Transcript is requested for every recording that becomes
	// Recorded with its audio.
	TranscribeRecordings bool
}

// Service runs meeting operations.
type Service struct {
	Dependencies
}

// NewService returns a Service that uses dependencies.
func NewService(dependencies Dependencies) *Service {
	return &Service{Dependencies: dependencies}
}

func (s *Service) actorOf(ctx context.Context, member organizations.Member, id organizations.ID) (Actor, error) {
	if member.Organization == "" {
		return Actor{}, organizations.ErrActiveOrganizationRequired
	}
	if id != member.Organization {
		return Actor{}, organizations.ErrNotFound
	}
	actor, err := s.Actors.MeetingActor(ctx, member)
	if err != nil {
		return Actor{}, fmt.Errorf("read actor: %w", err)
	}
	return actor, nil
}

func (s *Service) newID() (MeetingID, error) {
	id, err := uuid.NewRandomFromReader(s.Randomness)
	if err != nil {
		return "", fmt.Errorf("generate identifier: %w", err)
	}
	return MeetingID(id.String()), nil
}
