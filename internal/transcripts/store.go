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

// JobStore hands out the Transcripts in progress and takes their results.
type JobStore interface {
	// WaitingTranscripts returns the Transcripts of every Organization that are in progress and that no job
	// holds at now, oldest first, leaving out those put off until later. It sees nothing else.
	WaitingTranscripts(ctx context.Context, now time.Time) ([]Waiting, error)
	// ClaimTranscript makes claim.Job the only job of the Transcript, counts the attempt, and returns its
	// number, from 1. It returns 0 and changes nothing when the Transcript is no longer in progress, is put
	// off beyond claim.At, or another job holds it at claim.At.
	ClaimTranscript(ctx context.Context, claim Claim) (attempt int, err error)
	// CompleteTranscript stores the turns and marks the Transcript as ready with its Audit Record, in one
	// transaction. It reports false and stores nothing when completion.Claim.Job no longer holds the
	// Transcript or the audio of the meeting is no longer Available.
	CompleteTranscript(ctx context.Context, completion Completion) (stored bool, err error)
}

// UnfinishedStore keeps what became of a job that made no Transcript. Its methods change nothing when
// claim.Job no longer holds the Transcript.
type UnfinishedStore interface {
	// ReleaseTranscript lets another job take the Transcript at once, and does not count the attempt.
	ReleaseTranscript(ctx context.Context, claim Claim) error
	// PostponeTranscript lets another job take the Transcript from until on.
	PostponeTranscript(ctx context.Context, claim Claim, until time.Time) error
	// FailTranscript marks the Transcript as failed.
	FailTranscript(ctx context.Context, claim Claim) error
}
