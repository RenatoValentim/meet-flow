package postgres_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const (
	seedDeclaredSegment = `INSERT INTO recording_segments (meeting_id, organization_id, segment, chunks, end_offset_ms) VALUES ($1, $2, $3, $4, 60000)`
	seedHeldChunk       = `INSERT INTO audio_chunks (id, organization_id, meeting_id, segment, number, offset_ms, media_type, size_bytes, checksum, received_at)
		VALUES ($1, $2, $3, $4, $5, 0, 'audio/mp4', $6, decode(repeat('ab', 32), 'hex'), now())`
)

func (s participantSetting) declare(ctx context.Context, t *testing.T, meeting meetings.MeetingID, segment, chunks int) {
	t.Helper()
	tag, err := s.database.owner.Exec(ctx, seedDeclaredSegment, string(meeting), s.first.organization, segment, chunks)
	requireExec(t, tag, err)
}

func (s participantSetting) hold(ctx context.Context, t *testing.T, meeting meetings.MeetingID, segment, number, size int) {
	t.Helper()
	tag, err := s.database.owner.Exec(ctx, seedHeldChunk, uuid.NewString(), s.first.organization, string(meeting), segment, number, size)
	requireExec(t, tag, err)
}

func TestIntegrationTheChunksOfASegmentComeInOrderOfNumberAndOnlyForItsMeetingAndOrganization(t *testing.T) {
	ctx := context.Background()
	s := newParticipantSetting(ctx, t)
	other := newMeetingFor(s.first)
	if _, err := s.store.CreateMeeting(ctx, other); err != nil {
		t.Fatalf("create other meeting: %v", err)
	}
	s.declare(ctx, t, s.meeting.ID, 1, 3)
	s.declare(ctx, t, s.meeting.ID, 2, 1)
	s.declare(ctx, t, other.ID, 1, 1)
	s.hold(ctx, t, s.meeting.ID, 1, 3, 30)
	s.hold(ctx, t, s.meeting.ID, 1, 1, 10)
	s.hold(ctx, t, s.meeting.ID, 1, 2, 20)
	s.hold(ctx, t, s.meeting.ID, 2, 1, 99)
	s.hold(ctx, t, other.ID, 1, 1, 77)

	got, err := s.store.SegmentChunks(ctx, s.meeting.Organization, s.meeting.ID, 1)
	elsewhere, elsewhereErr := s.store.SegmentChunks(ctx, organizations.ID(s.second.organization), s.meeting.ID, 1)
	unknown, unknownErr := s.store.SegmentChunks(ctx, s.meeting.Organization, s.meeting.ID, 9)

	want := []meetings.StoredChunk{
		{Number: 1, MediaType: "audio/mp4", Size: 10}, {Number: 2, MediaType: "audio/mp4", Size: 20}, {Number: 3, MediaType: "audio/mp4", Size: 30},
	}
	if err != nil || len(got) != 3 || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
		t.Fatalf("got %+v (%v), want %+v", got, err, want)
	}
	if len(elsewhere) != 0 || elsewhereErr != nil || len(unknown) != 0 || unknownErr != nil {
		t.Fatalf("another Organization got %+v (%v), unknown segment got %+v (%v)", elsewhere, elsewhereErr, unknown, unknownErr)
	}
}

func TestIntegrationChunksOfASegmentTheRecordingNeverDeclaredAreNotListed(t *testing.T) {
	ctx := context.Background()
	s := newParticipantSetting(ctx, t)
	s.hold(ctx, t, s.meeting.ID, 1, 1, 10)

	got, err := s.store.SegmentChunks(ctx, s.meeting.Organization, s.meeting.ID, 1)

	if err != nil || len(got) != 0 {
		t.Fatalf("got %+v (%v)", got, err)
	}
}
