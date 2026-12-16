package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
)

const (
	moveToRecording    = `UPDATE meetings SET status = $2 WHERE id = $1 AND status = $3`
	insertConfirmation = `INSERT INTO recording_confirmations
		(id, meeting_id, membership_id, organization_notice_id, platform_notice_id, notice_version, confirmed_at)
		SELECT $1, mt.id, mt.organizer_membership_id, $3, $4, $5, $6 FROM meetings mt
		WHERE mt.id = $2 AND mt.organizer_membership_id = $7`
	insertRecordingDevice = `INSERT INTO recording_devices (meeting_id, secret_hash, created_at) VALUES ($1, $2, $3)`
	insertAttendances     = `INSERT INTO recording_attendances (confirmation_id, participant_id)
		SELECT $1, p.id FROM meeting_participants p WHERE p.meeting_id = $2 AND p.id = ANY($3::uuid[])`
)

// StartRecording stores the confirmation of start and its Audit Record, and moves the meeting from
// Scheduled to Recording, in one transaction within the scope of its Organization. The confirmation references the
// Recording Notice in effect, which must be the one start confirms. It returns
// meetings.ErrMeetingNotFound, meetings.ErrMeetingNotScheduled, meetings.ErrNoticeNotFound,
// meetings.ErrNoticeSuperseded, meetings.ErrPresentUnknown, or meetings.ErrStartDenied when the
// confirming Membership is not the Meeting Organizer.
func (s *Store) StartRecording(ctx context.Context, start meetings.NewRecording) (meetings.Confirmation, error) {
	var confirmed meetings.Confirmation
	err := s.inScope(ctx, activeOrganizationScope(start.Organization), func(tx pgx.Tx) error {
		if err := moveMeetingToRecording(ctx, tx, start); err != nil {
			return err
		}
		notice, err := confirmedNotice(ctx, tx, start)
		if err != nil {
			return err
		}
		if err := storeConfirmation(ctx, tx, start, notice); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, insertRecordingDevice, string(start.Meeting), start.DeviceSecretHash[:], start.ConfirmedAt); err != nil {
			return err
		}
		if err := insertMeetingRecord(ctx, tx, start.Record); err != nil {
			return err
		}
		confirmed = meetings.Confirmation{
			Meeting: start.Meeting, Membership: start.Membership, NoticeSource: notice.Source, NoticeID: notice.ID,
			NoticeVersion: notice.Version, ConfirmedAt: start.ConfirmedAt, Present: start.Present,
		}
		return nil
	})
	if err != nil {
		return meetings.Confirmation{}, fmt.Errorf("start recording: %w", err)
	}
	return confirmed, nil
}

func moveMeetingToRecording(ctx context.Context, tx pgx.Tx, start meetings.NewRecording) error {
	tag, err := tx.Exec(ctx, moveToRecording, string(start.Meeting), string(meetings.StatusRecording), string(meetings.StatusScheduled))
	if err != nil || tag.RowsAffected() == 1 {
		return err
	}
	var status string
	err = tx.QueryRow(ctx, meetingStatus, string(start.Meeting)).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return meetings.ErrMeetingNotFound
	}
	if err != nil {
		return err
	}
	return meetings.ErrMeetingNotScheduled
}

func confirmedNotice(ctx context.Context, tx pgx.Tx, start meetings.NewRecording) (meetings.Notice, error) {
	notice, err := noticeInEffect(ctx, tx)
	if err != nil {
		return meetings.Notice{}, err
	}
	if notice.ID != start.Notice {
		return meetings.Notice{}, meetings.ErrNoticeSuperseded
	}
	return notice, nil
}

func storeConfirmation(ctx context.Context, tx pgx.Tx, start meetings.NewRecording, notice meetings.Notice) error {
	var organizationNotice, platformNotice *string
	noticeID := string(notice.ID)
	if notice.Source == meetings.NoticeSourceOrganization {
		organizationNotice = &noticeID
	} else {
		platformNotice = &noticeID
	}
	tag, err := tx.Exec(ctx, insertConfirmation, start.ID, string(start.Meeting), organizationNotice, platformNotice,
		notice.Version, start.ConfirmedAt, string(start.Membership))
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return meetings.ErrStartDenied
	}
	if len(start.Present) == 0 {
		return nil
	}
	tag, err = tx.Exec(ctx, insertAttendances, start.ID, string(start.Meeting), participantIDs(start.Present))
	if err != nil {
		return err
	}
	if int(tag.RowsAffected()) != len(start.Present) {
		return meetings.ErrPresentUnknown
	}
	return nil
}

func participantIDs(present []meetings.ParticipantID) []string {
	ids := make([]string, len(present))
	for i, participant := range present {
		ids[i] = string(participant)
	}
	return ids
}

func noticeInEffect(ctx context.Context, tx pgx.Tx) (meetings.Notice, error) {
	found, err := scanNotice(tx.QueryRow(ctx, selectOrganizationNotice), meetings.NoticeSourceOrganization)
	if errors.Is(err, pgx.ErrNoRows) {
		found, err = scanNotice(tx.QueryRow(ctx, selectPlatformNotice), meetings.NoticeSourcePlatform)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return meetings.Notice{}, meetings.ErrNoticeNotFound
	}
	return found, err
}
