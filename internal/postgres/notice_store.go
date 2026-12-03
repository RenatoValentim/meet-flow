package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const (
	lockNoticeVersions   = `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`
	platformNoticeLock   = "platform_recording_notice"
	insertPlatformNotice = `INSERT INTO platform_recording_notices (id, version, body, published_by, published_at)
		SELECT $1, COALESCE(MAX(version), 0) + 1, $2, $3, $4 FROM platform_recording_notices
		RETURNING version`
	insertOrganizationNotice = `INSERT INTO organization_recording_notices (id, version, body, published_by, published_at)
		SELECT $1, COALESCE(MAX(version), 0) + 1, $2, $3, $4 FROM organization_recording_notices
		RETURNING version`
	selectOrganizationNotice = `SELECT id::text, version, body, published_at FROM organization_recording_notices ORDER BY version DESC LIMIT 1`
	selectPlatformNotice     = `SELECT id::text, version, body, published_at FROM platform_recording_notices ORDER BY version DESC LIMIT 1`
)

// PublishPlatformNotice stores notice as the next version of the platform default Recording Notice,
// with record, in platform scope.
func (s *Store) PublishPlatformNotice(ctx context.Context, notice meetings.NewNotice, record audit.Record) (meetings.Notice, error) {
	return s.publishNotice(ctx, platformScope(), platformNoticeLock, insertPlatformNotice, meetings.NoticeSourcePlatform, notice, record)
}

// PublishOrganizationNotice stores notice as the next version of its Organization's Recording Notice,
// with record, within the scope of that Organization.
func (s *Store) PublishOrganizationNotice(ctx context.Context, notice meetings.NewNotice, record audit.Record) (meetings.Notice, error) {
	return s.publishNotice(ctx, activeOrganizationScope(notice.Organization), string(notice.Organization),
		insertOrganizationNotice, meetings.NoticeSourceOrganization, notice, record)
}

func (s *Store) publishNotice(
	ctx context.Context, current scope, lock, insert string, source meetings.NoticeSource,
	notice meetings.NewNotice, record audit.Record,
) (meetings.Notice, error) {
	published := meetings.Notice{ID: notice.ID, Source: source, Text: notice.Text, PublishedAt: notice.PublishedAt}
	err := s.inScope(ctx, current, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, lockNoticeVersions, string(source)+":"+lock); err != nil {
			return err
		}
		err := tx.QueryRow(ctx, insert, notice.ID, notice.Text, string(notice.PublishedBy), notice.PublishedAt).Scan(&published.Version)
		if err != nil {
			return err
		}
		return insertRecord(ctx, tx, record)
	})
	if err != nil {
		return meetings.Notice{}, fmt.Errorf("publish recording notice: %w", err)
	}
	return published, nil
}

// NoticeInEffect returns the latest Recording Notice of organization, or else the latest platform
// default, reading within the scope of that Organization. It returns meetings.ErrNoticeNotFound when
// neither exists.
func (s *Store) NoticeInEffect(ctx context.Context, organization organizations.ID) (meetings.Notice, error) {
	var found meetings.Notice
	err := s.inScope(ctx, activeOrganizationScope(organization), func(tx pgx.Tx) error {
		var err error
		found, err = scanNotice(tx.QueryRow(ctx, selectOrganizationNotice), meetings.NoticeSourceOrganization)
		if errors.Is(err, pgx.ErrNoRows) {
			found, err = scanNotice(tx.QueryRow(ctx, selectPlatformNotice), meetings.NoticeSourcePlatform)
		}
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return meetings.Notice{}, meetings.ErrNoticeNotFound
	}
	if err != nil {
		return meetings.Notice{}, fmt.Errorf("find recording notice in effect: %w", err)
	}
	return found, nil
}

func scanNotice(row pgx.Row, source meetings.NoticeSource) (meetings.Notice, error) {
	notice := meetings.Notice{Source: source}
	err := row.Scan(&notice.ID, &notice.Version, &notice.Text, &notice.PublishedAt)
	return notice, err
}
