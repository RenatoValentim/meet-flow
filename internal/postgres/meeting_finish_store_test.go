package postgres_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
)

const makeUploading = `UPDATE meetings SET status = 'uploading' WHERE id = $1`

func TestIntegrationFinishingARecordingMovesOnlyThatMeetingToRecorded(t *testing.T) {
	ctx := context.Background()
	s := newParticipantSetting(ctx, t)
	other := uuid.NewString()
	tag, err := s.database.owner.Exec(ctx, seedMeeting, other, s.first.organization, s.first.department, s.first.membership, storeNow())
	requireExec(t, tag, err)
	tag, err = s.database.owner.Exec(ctx, makeUploading, other)
	requireExec(t, tag, err)

	s.finishedWithChunks(ctx, t, 1)

	var otherStatus string
	if err := s.database.owner.QueryRow(ctx, `SELECT status FROM meetings WHERE id = $1`, other).Scan(&otherStatus); err != nil {
		t.Fatalf("read status: %v", err)
	}
	if s.status(ctx, t) != meetings.StatusRecorded || otherStatus != string(meetings.StatusUploading) {
		t.Fatalf("finished meeting %s, other meeting %s", s.status(ctx, t), otherStatus)
	}
}
