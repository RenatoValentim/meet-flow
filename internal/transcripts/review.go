package transcripts

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

var (
	// ErrNotReady means the meeting has no Transcript that can be read.
	ErrNotReady = errors.New("transcript not ready")
	// ErrTranscriptChanged means the Transcript was changed after the revision the person was looking at.
	ErrTranscriptChanged = errors.New("transcript changed")
)

// Review tells who marked a Transcript as reviewed, by the name that person has in the Organization, and when.
// By is empty when the Organization no longer knows the name.
type Review struct {
	By string
	At time.Time
}

// NewReview marks Revision of a Transcript as reviewed. Record tells who did it and when.
type NewReview struct {
	Waiting
	Revision int
	Record   audit.Record
}

// ReviewStore keeps the reviews of Transcripts.
type ReviewStore interface {
	// ReviewTranscript marks the Transcript as reviewed and stores review.Record, in one transaction. It returns
	// ErrTranscriptChanged and changes nothing when the Transcript is not ready, is reviewed already, or is no
	// longer at review.Revision.
	ReviewTranscript(ctx context.Context, review NewReview) error
}

// Review marks the Transcript as reviewed by member and returns it as it is then. One that is already reviewed is
// left as it is. Any later change removes the mark. It returns meetings.ErrMeetingNotFound for a meeting member
// may not read, meetings.ErrEditDenied for one member may read but not edit, ErrNotReady, or
// ErrTranscriptChanged when somebody changed the Transcript after revision.
func (s *Service) Review(
	ctx context.Context, member organizations.Member, id organizations.ID, rawMeeting string, revision int,
) (Transcript, error) {
	meeting, stored, err := s.editable(ctx, member, id, rawMeeting)
	if err != nil {
		return Transcript{}, err
	}
	if stored.Status != StatusReady {
		return Transcript{}, ErrNotReady
	}
	if stored.Revision != revision {
		return Transcript{}, ErrTranscriptChanged
	}
	if stored.Review == nil {
		review := NewReview{Waiting: Waiting{Organization: id, Meeting: meeting.ID}, Revision: revision}
		if review.Record, err = s.recordOf(member, review.Waiting, audit.ActionTranscriptReviewed); err != nil {
			return Transcript{}, err
		}
		if err := s.Reviews.ReviewTranscript(ctx, review); err != nil {
			return Transcript{}, fmt.Errorf("review transcript: %w", err)
		}
	}
	return s.Read(ctx, member, id, rawMeeting)
}
