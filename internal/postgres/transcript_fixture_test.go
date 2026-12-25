package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
	"github.com/RenatoValentim/meet-flow/internal/transcripts"
)

const (
	transcriptionScope = "meet_flow.transcription_scope"
	seedTranscript     = `INSERT INTO transcripts (meeting_id, organization_id, status, requested_at, ready_at)
		VALUES ($1, $2, $3, $4, CASE WHEN $3 = 'ready' THEN now() END)`
	seedTurn = `INSERT INTO transcript_turns (meeting_id, position, organization_id, start_ms, end_ms, segment, audio_offset_ms, voice, sealed_text, overlapping, unintelligible)
		VALUES ($1, 1, $2, 0, 1000, 1, 0, 1, 'sealed', false, false)`
	seedVoiceName  = `INSERT INTO transcript_voice_names (meeting_id, voice, organization_id, sealed_name) VALUES ($1, 1, $2, 'sealed')`
	seedCorrection = `INSERT INTO transcript_corrections (meeting_id, turn, version, organization_id, sealed_text, corrected_by, corrected_at)
		SELECT $1, 1, 1, $2, 'sealed', id, now() FROM users LIMIT 1`
	writeCorrection = `INSERT INTO transcript_corrections (meeting_id, turn, version, organization_id, sealed_text, corrected_by, corrected_at)
		VALUES ($1, 1, 1, $2, 'sealed', $3, now())`
	countTranscriptAudit = `SELECT count(*) FROM audit_records WHERE meeting_id = $1 AND action = 'transcript_ready' AND actor_user_id IS NULL`
)

func (s expirySetting) seedTranscript(ctx context.Context, t *testing.T, owner tenant, status string, requestedAt time.Time) string {
	t.Helper()
	id := s.seedRecorded(ctx, t, owner, "available", requestedAt)
	tag, err := s.database.owner.Exec(ctx, seedTranscript, id, owner.organization, status, requestedAt)
	requireExec(t, tag, err)
	return id
}

func claimOf(owner tenant, meeting string, at time.Time) transcripts.Claim {
	return transcripts.Claim{
		Waiting: transcripts.Waiting{Organization: organizations.ID(owner.organization), Meeting: meetings.MeetingID(meeting)},
		Job:     uuid.NewString(), At: at, Until: at.Add(time.Hour),
	}
}

func (s expirySetting) claim(ctx context.Context, t *testing.T, claim transcripts.Claim) bool {
	t.Helper()
	return s.attempt(ctx, t, claim) > 0
}

func (s expirySetting) attempt(ctx context.Context, t *testing.T, claim transcripts.Claim) int {
	t.Helper()
	attempt, err := s.store.ClaimTranscript(ctx, claim)
	if err != nil {
		t.Fatalf("claim: %v", err)
	}
	return attempt
}

func (s expirySetting) complete(ctx context.Context, t *testing.T, completion transcripts.Completion) bool {
	t.Helper()
	stored, err := s.store.CompleteTranscript(ctx, completion)
	if err != nil {
		t.Fatalf("complete: %v", err)
	}
	return stored
}

func (s expirySetting) transcript(ctx context.Context, t *testing.T, owner tenant, meeting string) transcripts.StoredTranscript {
	t.Helper()
	found, err := s.store.FindTranscript(ctx, organizations.ID(owner.organization), meetings.MeetingID(meeting))
	if err != nil {
		t.Fatalf("find: %v", err)
	}
	return found
}

func (s expirySetting) transcriptRecords(ctx context.Context, t *testing.T, meeting string) int {
	t.Helper()
	var count int
	if err := s.database.owner.QueryRow(ctx, countTranscriptAudit, meeting).Scan(&count); err != nil {
		t.Fatalf("count audit records: %v", err)
	}
	return count
}

func completionOf(claim transcripts.Claim) transcripts.Completion {
	return transcripts.Completion{
		Claim: claim, At: claim.At.Add(time.Minute), VoicesNeedChecking: true,
		Turns: []transcripts.SealedTurn{
			{Turn: transcripts.Turn{Number: 1, Start: 0, End: 1500 * time.Millisecond, Audio: transcripts.AudioPosition{Segment: 1}, Voice: 1, Overlapping: true}, SealedText: []byte("one")},
			{Turn: transcripts.Turn{Number: 2, Start: 2 * time.Second, End: 3 * time.Second, Audio: transcripts.AudioPosition{Segment: 2, Offset: 500 * time.Millisecond}, Voice: 2, Unintelligible: true}, SealedText: []byte{}},
		},
		Record: audit.Record{
			ID: uuid.NewString(), Action: audit.ActionTranscriptReady, OrganizationID: string(claim.Organization),
			OccurredAt: claim.At, MeetingID: string(claim.Meeting),
		},
	}
}
