package transcripts

import (
	"context"
	"fmt"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

// Completion is the result of a job ready to be stored. Record is the Audit Record, which has no actor and
// holds identifiers only.
type Completion struct {
	Claim              Claim
	At                 time.Time
	Turns              []SealedTurn
	VoicesNeedChecking bool
	Record             audit.Record
}

// StoredTranscript is a Transcript as it is kept, its turns in order and their text encrypted. RetriedAt is
// when people retried it, and VoiceNames holds the voices a person named. LastTurn is the highest number a turn
// ever had, and LastVoice the highest voice, so a new one is never confused with one that is gone.
// Revision counts the changes people made. Review is nil until somebody reviews that revision, and
// NeedsNewReview tells that a change removed an earlier one.
type StoredTranscript struct {
	Status             Status
	Turns              []SealedTurn
	VoicesNeedChecking bool
	RetriedAt          []time.Time
	VoiceNames         []SealedVoiceName
	LastTurn           int
	LastVoice          Voice
	Revision           int
	Review             *Review
	NeedsNewReview     bool
}

// Store reads the Transcripts of the active Organization.
type Store interface {
	// FindTranscript returns the Transcript of meeting, or one with StatusUnavailable when that Organization
	// keeps none for it.
	FindTranscript(ctx context.Context, organization organizations.ID, meeting meetings.MeetingID) (StoredTranscript, error)
}

// Sealer encrypts text so it opens only for its owner.
type Sealer interface {
	// Seal encrypts plaintext and binds it to owner.
	Seal(plaintext, owner []byte) ([]byte, error)
	// Open decrypts a value sealed for owner. It fails when the value was altered or sealed for another
	// owner.
	Open(sealed, owner []byte) ([]byte, error)
}

func turnOwner(organization organizations.ID, meeting meetings.MeetingID, position int) []byte {
	return fmt.Appendf(nil, "%s/%s/turn/%d", organization, meeting, position)
}

func (s *Service) sealTurns(meeting Waiting, turns []Turn) ([]SealedTurn, error) {
	sealed := make([]SealedTurn, len(turns))
	for i, turn := range turns {
		text, err := s.Sealer.Seal([]byte(turn.Text), turnOwner(meeting.Organization, meeting.Meeting, i+1))
		if err != nil {
			return nil, fmt.Errorf("seal turn %d: %w", i+1, err)
		}
		turn.Number, turn.Text = i+1, ""
		sealed[i] = SealedTurn{Turn: turn, SealedText: text}
	}
	return sealed, nil
}

func (s *Service) openTurns(meeting Waiting, sealed []SealedTurn) ([]Turn, error) {
	turns := make([]Turn, len(sealed))
	for i, stored := range sealed {
		owner := turnOwner(meeting.Organization, meeting.Meeting, stored.Number)
		if stored.Version > 0 {
			owner = correctionOwner(meeting.Organization, meeting.Meeting, stored.Number, stored.Version)
		}
		text, err := s.Sealer.Open(stored.SealedText, owner)
		if err != nil {
			return nil, fmt.Errorf("open turn %d: %w", stored.Number, err)
		}
		turns[i] = stored.Turn
		turns[i].Text = string(text)
	}
	return turns, nil
}
