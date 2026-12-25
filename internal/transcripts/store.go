package transcripts

import (
	"context"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

// Waiting names a meeting whose Transcript is in progress with no job running for it.
type Waiting struct {
	Organization organizations.ID
	Meeting      meetings.MeetingID
}

// Claim is one job taking a waiting Transcript. Until is when another job may take it, should this one
// never end.
type Claim struct {
	Waiting
	Job   string
	At    time.Time
	Until time.Time
}

// SealedTurn is a Turn whose text is encrypted. Its Text is empty.
type SealedTurn struct {
	Turn
	SealedText []byte
}

// JobStore keeps the Transcripts in progress.
type JobStore interface {
	// WaitingTranscripts returns the Transcripts of every Organization that are in progress and that no job
	// holds at now, oldest first. It sees nothing else.
	WaitingTranscripts(ctx context.Context, now time.Time) ([]Waiting, error)
	// ClaimTranscript makes claim.Job the only job of the Transcript. It reports false and changes nothing
	// when the Transcript is no longer in progress or another job holds it at claim.At.
	ClaimTranscript(ctx context.Context, claim Claim) (claimed bool, err error)
	// ReleaseTranscript lets another job take the Transcript claim.Job holds. It changes nothing when
	// claim.Job no longer holds it.
	ReleaseTranscript(ctx context.Context, claim Claim) error
	// FailTranscript marks the Transcript claim.Job holds as failed. It changes nothing when claim.Job no
	// longer holds it.
	FailTranscript(ctx context.Context, claim Claim) error
	// CompleteTranscript stores the turns and marks the Transcript as ready with its Audit Record, in one
	// transaction. It reports false and stores nothing when completion.Claim.Job no longer holds the
	// Transcript or the audio of the meeting is no longer Available.
	CompleteTranscript(ctx context.Context, completion Completion) (stored bool, err error)
}
