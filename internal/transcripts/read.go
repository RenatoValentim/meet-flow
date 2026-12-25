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
func (s *Service) Read(
	ctx context.Context, member organizations.Member, id organizations.ID, rawMeeting string,
) (Transcript, error) {
	meeting, err := s.Meetings.Read(ctx, member, id, rawMeeting)
	if err != nil {
		return Transcript{}, err
	}
	stored, err := s.Store.FindTranscript(ctx, id, meeting.ID)
	if err != nil {
		return Transcript{}, fmt.Errorf("find transcript: %w", err)
	}
	if stored.Status != StatusReady {
		return Transcript{Status: stored.Status}, nil
	}
	turns, err := s.openTurns(Waiting{Organization: id, Meeting: meeting.ID}, stored.Turns)
	if err != nil {
		return Transcript{}, err
	}
	var gaps []meetings.Span
	if meeting.Recording != nil {
		gaps = meeting.Recording.Gaps
	}
	return Transcript{
		Status: StatusReady, Entries: inTimeOrder(turns, gaps), VoicesNeedChecking: stored.VoicesNeedChecking,
	}, nil
}
