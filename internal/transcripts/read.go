package transcripts

import (
	"context"
	"fmt"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

// Read returns the Transcript of a meeting of Organization id, under the same read rule as the meeting: it
// returns meetings.ErrMeetingNotFound for a meeting that does not exist and for one member may not read,
// with the same answer for both. A ready Transcript stays readable after the audio is gone. The gaps of
// the recording are among its entries, so missing audio never reads as silence.
// A failed Transcript tells a person who may edit the meeting whether it can be retried.
func (s *Service) Read(
	ctx context.Context, member organizations.Member, id organizations.ID, rawMeeting string,
) (Transcript, error) {
	meeting, mayEdit, err := s.Meetings.ReadWithEditRight(ctx, member, id, rawMeeting)
	if err != nil {
		return Transcript{}, err
	}
	stored, err := s.Store.FindTranscript(ctx, id, meeting.ID)
	if err != nil {
		return Transcript{}, fmt.Errorf("find transcript: %w", err)
	}
	if stored.Status != StatusReady {
		unread := Transcript{Status: stored.Status}
		if stored.Status == StatusFailed && mayEdit {
			unread.Retry = s.offerRetry(meeting, stored)
		}
		return unread, nil
	}
	of := Waiting{Organization: id, Meeting: meeting.ID}
	current, err := s.open(of, meeting, stored)
	if err != nil {
		return Transcript{}, err
	}
	return Transcript{
		Status: StatusReady, Entries: inTimeOrder(current.turns, current.gaps), VoicesNeedChecking: stored.VoicesNeedChecking,
		Voices: current.voices, CanCorrect: mayEdit, Revision: stored.Revision, Review: stored.Review, NeedsNewReview: stored.NeedsNewReview,
	}, nil
}

func gapsOf(meeting meetings.Meeting) []meetings.Span {
	if meeting.Recording == nil {
		return nil
	}
	return meeting.Recording.Gaps
}
