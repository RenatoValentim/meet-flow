package meetings_test

import (
	"context"
	"crypto/rand"
	"errors"
	"strings"
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const otherOrganization organizations.ID = "9c858073-0f2f-4b1a-8a7e-1f0f5d6a1b2c"

type fakePlatformAdmins struct{ allowed bool }

func (f fakePlatformAdmins) IsPlatformAdmin(context.Context, identity.UserID) (bool, error) {
	return f.allowed, nil
}

type fakeOrganizationAdmins struct{ allowed bool }

func (f fakeOrganizationAdmins) IsOrganizationAdmin(context.Context, organizations.Member) (bool, error) {
	return f.allowed, nil
}

type fakeNoticeStore struct {
	published []meetings.NewNotice
	records   []audit.Record
	inEffect  meetings.Notice
	err       error
}

func (f *fakeNoticeStore) PublishPlatformNotice(_ context.Context, notice meetings.NewNotice, record audit.Record) (meetings.Notice, error) {
	f.published, f.records = append(f.published, notice), append(f.records, record)
	return meetings.Notice{ID: notice.ID, Version: 1, Source: meetings.NoticeSourcePlatform, Text: notice.Text}, f.err
}

func (f *fakeNoticeStore) PublishOrganizationNotice(_ context.Context, notice meetings.NewNotice, record audit.Record) (meetings.Notice, error) {
	f.published, f.records = append(f.published, notice), append(f.records, record)
	return meetings.Notice{ID: notice.ID, Version: 1, Source: meetings.NoticeSourceOrganization, Text: notice.Text}, f.err
}

func (f *fakeNoticeStore) NoticeInEffect(context.Context, organizations.ID) (meetings.Notice, error) {
	return f.inEffect, f.err
}

func newNoticeService(platform, admin bool, actors fakeActors, store *fakeNoticeStore) *meetings.NoticeService {
	return meetings.NewNoticeService(meetings.NoticeDependencies{
		Clock: fakeClock{}, Randomness: rand.Reader, PlatformAdmins: fakePlatformAdmins{platform},
		OrganizationAdmins: fakeOrganizationAdmins{admin}, Actors: actors, Store: store,
	})
}

func actorWithRole(role directory.Role) fakeActors {
	return fakeActors{actor: meetings.Actor{Departments: map[organizations.DepartmentID]directory.Role{department: role}}}
}

func TestComponentAPlatformAdminPublishesTheDefaultNoticeWithAnAuditRecordWithoutContent(t *testing.T) {
	store := &fakeNoticeStore{}

	notice, err := newNoticeService(true, false, fakeActors{}, store).
		PublishPlatform(context.Background(), "platform-user", "  This meeting is recorded.  ")

	if err != nil || notice.Text != "This meeting is recorded." || notice.Source != meetings.NoticeSourcePlatform {
		t.Fatalf("notice %+v, error %v", notice, err)
	}
	record := store.records[0]
	if record.Action != audit.ActionDefaultRecordingNoticePublished || record.Actor != "platform-user" ||
		record.OrganizationID != "" || record.OccurredAt != now() || strings.Contains(record.ID, "recorded") {
		t.Fatalf("audit record %+v", record)
	}
}

func TestComponentOnlyAPlatformAdminPublishesTheDefaultNotice(t *testing.T) {
	store := &fakeNoticeStore{}

	_, err := newNoticeService(false, true, fakeActors{}, store).PublishPlatform(context.Background(), "user", "Text")

	if !errors.Is(err, organizations.ErrPlatformAdminRequired) || len(store.published) != 0 {
		t.Fatalf("error %v, published %d", err, len(store.published))
	}
}

func TestComponentAnOrganizationAdminPublishesTheOrganizationNotice(t *testing.T) {
	store := &fakeNoticeStore{}

	notice, err := newNoticeService(false, true, fakeActors{}, store).
		PublishOrganization(context.Background(), actingMember(), organization, "Recorded for minutes.")

	if err != nil || notice.Source != meetings.NoticeSourceOrganization {
		t.Fatalf("notice %+v, error %v", notice, err)
	}
	record := store.records[0]
	if record.Action != audit.ActionRecordingNoticePublished || record.OrganizationID != string(organization) ||
		record.Actor != actingMember().User || store.published[0].Organization != organization {
		t.Fatalf("audit record %+v, published %+v", record, store.published[0])
	}
}

func TestComponentOnlyAnOrganizationAdminOfTheActiveOrganizationPublishesItsNotice(t *testing.T) {
	cases := map[string]struct {
		admin  bool
		member organizations.Member
		id     organizations.ID
		want   error
	}{
		"not an admin":         {false, actingMember(), organization, organizations.ErrOrganizationAdminRequired},
		"another Organization": {true, actingMember(), otherOrganization, organizations.ErrNotFound},
		"no active":            {true, organizations.Member{User: "u"}, organization, organizations.ErrActiveOrganizationRequired},
	}
	for name, c := range cases {
		store := &fakeNoticeStore{}
		_, err := newNoticeService(true, c.admin, fakeActors{}, store).PublishOrganization(context.Background(), c.member, c.id, "Text")
		if !errors.Is(err, c.want) || len(store.published) != 0 {
			t.Errorf("%s: error %v, published %d", name, err, len(store.published))
		}
	}
}

func TestComponentANoticeIsLimitedTo20000CharactersAndCannotBeEmpty(t *testing.T) {
	cases := map[string]struct {
		text string
		want error
	}{
		"blank": {"  \n ", meetings.ErrInvalidNotice},
		"20001": {strings.Repeat("a", 20001), meetings.ErrInvalidNotice},
		"20000": {strings.Repeat("é", 20000), nil},
	}
	for name, c := range cases {
		_, err := newNoticeService(true, true, fakeActors{}, &fakeNoticeStore{}).PublishPlatform(context.Background(), "user", c.text)
		if !errors.Is(err, c.want) {
			t.Errorf("%s: error %v, want %v", name, err, c.want)
		}
	}
}

func TestComponentOnlyWhoCanCreateMeetingsReadsTheNoticeInEffect(t *testing.T) {
	store := &fakeNoticeStore{inEffect: meetings.Notice{Version: 3, Text: "Text"}}
	cases := map[string]struct {
		actors fakeActors
		want   error
	}{
		"collaborator": {collaborator(), nil},
		"manager":      {actorWithRole(directory.RoleDepartmentManager), nil},
		"reader":       {actorWithRole(directory.RoleDepartmentReader), meetings.ErrNoticeAccessDenied},
		"auditor":      {fakeActors{actor: meetings.Actor{OrganizationAuditor: true}}, meetings.ErrNoticeAccessDenied},
		"nobody":       {fakeActors{}, meetings.ErrNoticeAccessDenied},
	}
	for name, c := range cases {
		notice, err := newNoticeService(false, false, c.actors, store).InEffect(context.Background(), actingMember(), organization)
		if !errors.Is(err, c.want) || c.want == nil && notice.Version != 3 {
			t.Errorf("%s: notice %+v, error %v", name, notice, err)
		}
	}
}

func TestComponentTheNoticeOfAnotherOrganizationIsNotReadable(t *testing.T) {
	_, err := newNoticeService(false, false, collaborator(), &fakeNoticeStore{}).
		InEffect(context.Background(), actingMember(), otherOrganization)

	if !errors.Is(err, organizations.ErrNotFound) {
		t.Fatalf("error %v", err)
	}
}
