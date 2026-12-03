package postgres_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
	"github.com/RenatoValentim/meet-flow/internal/postgres"
)

func noticeFor(owner tenant, text string) meetings.NewNotice {
	return meetings.NewNotice{ID: meetings.NoticeID(uuid.NewString()), Organization: organizations.ID(owner.organization), Text: text,
		PublishedBy: identity.UserID(owner.user), PublishedAt: storeNow()}
}

func noticeRecord(owner tenant, action audit.Action, organization string) audit.Record {
	return audit.Record{ID: uuid.NewString(), Actor: identity.UserID(owner.user), Action: action,
		OrganizationID: organization, OccurredAt: storeNow()}
}

func publishPlatform(ctx context.Context, t *testing.T, store *postgres.Store, owner tenant, text string) meetings.Notice {
	t.Helper()
	notice := noticeFor(owner, text)
	notice.Organization = ""
	published, err := store.PublishPlatformNotice(ctx, notice, noticeRecord(owner, audit.ActionDefaultRecordingNoticePublished, ""))
	if err != nil {
		t.Fatalf("publish platform notice: %v", err)
	}
	return published
}

func publishOrganization(ctx context.Context, t *testing.T, store *postgres.Store, owner tenant, text string) meetings.Notice {
	t.Helper()
	published, err := store.PublishOrganizationNotice(ctx, noticeFor(owner, text),
		noticeRecord(owner, audit.ActionRecordingNoticePublished, owner.organization))
	if err != nil {
		t.Fatalf("publish organization notice: %v", err)
	}
	return published
}

func TestIntegrationEachPublicationIsTheNextVersionAndTheOrganizationsLatestBeatsTheDefault(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)
	store := postgres.NewStore(f.database.restricted)

	if _, err := store.NoticeInEffect(ctx, organizations.ID(f.first.organization)); !errors.Is(err, meetings.ErrNoticeNotFound) {
		t.Fatalf("with nothing published: %v", err)
	}
	publishPlatform(ctx, t, store, f.first, "Default 1")
	second := publishPlatform(ctx, t, store, f.first, "Default 2")
	fallback, err := store.NoticeInEffect(ctx, organizations.ID(f.first.organization))
	if err != nil || fallback.Text != "Default 2" || fallback.Version != 2 || fallback.Source != meetings.NoticeSourcePlatform ||
		fallback.ID != second.ID || !fallback.PublishedAt.Equal(storeNow()) {
		t.Fatalf("default in effect %+v, %v", fallback, err)
	}

	publishOrganization(ctx, t, store, f.first, "Own 1")
	own := publishOrganization(ctx, t, store, f.first, "Own 2")
	inEffect, err := store.NoticeInEffect(ctx, organizations.ID(f.first.organization))
	if err != nil || inEffect.Text != "Own 2" || inEffect.Version != 2 || own.Version != 2 ||
		inEffect.Source != meetings.NoticeSourceOrganization {
		t.Fatalf("own in effect %+v, %v", inEffect, err)
	}
	other, err := store.NoticeInEffect(ctx, organizations.ID(f.second.organization))
	if err != nil || other.Text != "Default 2" {
		t.Fatalf("another Organization sees %+v, %v", other, err)
	}
}

func TestIntegrationAPublicationStoresItsAuditRecord(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)
	store := postgres.NewStore(f.database.restricted)

	publishPlatform(ctx, t, store, f.first, "Default")
	publishOrganization(ctx, t, store, f.first, "Own")

	var total int
	err := f.database.owner.QueryRow(ctx,
		`SELECT count(*) FROM audit_records WHERE action IN ('default_recording_notice_published', 'recording_notice_published')`).Scan(&total)
	if err != nil || total != 2 {
		t.Fatalf("%d audit records, error %v", total, err)
	}
}

func TestIntegrationAFailedPublicationLeavesNoNoticeBehind(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)
	store := postgres.NewStore(f.database.restricted)
	record := noticeRecord(f.first, audit.Action("not_an_action"), f.first.organization)

	_, err := store.PublishOrganizationNotice(ctx, noticeFor(f.first, "Own"), record)

	if err == nil {
		t.Fatal("publication with an invalid audit record succeeded")
	}
	if _, err := store.NoticeInEffect(ctx, organizations.ID(f.first.organization)); !errors.Is(err, meetings.ErrNoticeNotFound) {
		t.Fatalf("notice left behind: %v", err)
	}
}

func TestIntegrationPublishedNoticesAreNeverChangedOrDeleted(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)
	for _, table := range []string{"platform_recording_notices", "organization_recording_notices"} {
		for _, privilege := range []string{"UPDATE", "DELETE", "TRUNCATE"} {
			var held bool
			err := f.database.restricted.QueryRow(ctx, `SELECT has_table_privilege(current_user, $1, $2)`, table, privilege).Scan(&held)
			if err != nil || held {
				t.Errorf("%s on %s: held = %v, error %v", privilege, table, held, err)
			}
		}
	}
}
