package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
	"github.com/RenatoValentim/meet-flow/internal/postgres"
)

type participantSetting struct {
	isolationFixture
	store   *postgres.Store
	meeting meetings.NewMeeting
	added   *int
}

func newParticipantSetting(ctx context.Context, t *testing.T) participantSetting {
	t.Helper()
	f := newIsolationFixture(ctx, t)
	s := participantSetting{isolationFixture: f, store: postgres.NewStore(f.database.restricted), meeting: newMeetingFor(f.first), added: new(int)}
	if _, err := s.store.CreateMeeting(ctx, s.meeting); err != nil {
		t.Fatalf("create meeting: %v", err)
	}
	return s
}

func (s participantSetting) colleague(ctx context.Context, t *testing.T, status string) directory.MembershipID {
	t.Helper()
	user, membership := uuid.NewString(), uuid.NewString()
	tag, err := s.database.owner.Exec(ctx, seedUser, user, user+"@exemplo.example")
	requireExec(t, tag, err)
	tag, err = s.database.owner.Exec(ctx, seedMembership, membership, user, s.first.organization, storeNow())
	requireExec(t, tag, err)
	tag, err = s.database.owner.Exec(ctx, `UPDATE memberships SET status = $2 WHERE id = $1`, membership, status)
	requireExec(t, tag, err)
	return directory.MembershipID(membership)
}

func (s participantSetting) add(ctx context.Context, participant meetings.Participant) error {
	*s.added++
	_, err := s.store.AddParticipant(ctx, s.meeting.Organization, s.meeting.ID, participant,
		storeNow().Add(time.Duration(*s.added)*time.Second), auditChange(s))
	return err
}

func auditChange(s participantSetting) audit.MeetingRecord {
	return audit.MeetingRecord{
		Record: audit.Record{
			ID: uuid.NewString(), Actor: identity.UserID(s.first.user), Action: audit.ActionMeetingParticipantAdded,
			OrganizationID: s.first.organization, OccurredAt: storeNow(),
		},
		MeetingID: string(s.meeting.ID), Fields: []string{"participants"},
	}
}

func TestIntegrationInternalAndExternalParticipantsAreStoredAndListedInOrder(t *testing.T) {
	ctx := context.Background()
	s := newParticipantSetting(ctx, t)
	colleague := s.colleague(ctx, t, "active")
	want := []meetings.Participant{{Membership: colleague}, {Name: "Ana Souza", Role: "Auditora"}, {Name: "Bruno"}}

	for _, participant := range want {
		if err := s.add(ctx, participant); err != nil {
			t.Fatalf("add %+v: %v", participant, err)
		}
	}
	listed, err := s.store.ListParticipants(ctx, s.meeting.Organization, s.meeting.ID)
	internal, internalErr := s.store.IsParticipant(ctx, s.meeting.Organization, s.meeting.ID, colleague)
	outsider, outsiderErr := s.store.IsParticipant(ctx, s.meeting.Organization, s.meeting.ID, directory.MembershipID(s.first.membership))

	for i := range listed {
		if listed[i].ID == "" {
			t.Fatalf("participant %d has no identifier", i)
		}
		listed[i].ID = ""
	}
	if err != nil || fmt.Sprint(listed) != fmt.Sprint(want) {
		t.Fatalf("listed %+v, error %v, want %+v", listed, err, want)
	}
	if internalErr != nil || !internal || outsiderErr != nil || outsider {
		t.Fatalf("internal %v (%v), outsider %v (%v)", internal, internalErr, outsider, outsiderErr)
	}
}

func TestIntegrationAnExternalParticipantNeverBecomesAUser(t *testing.T) {
	ctx := context.Background()
	s := newParticipantSetting(ctx, t)
	var before, after int
	count := func(into *int) {
		if err := s.database.owner.QueryRow(ctx, `SELECT (SELECT count(*) FROM users) + (SELECT count(*) FROM memberships)`).Scan(into); err != nil {
			t.Fatalf("count: %v", err)
		}
	}
	count(&before)

	err := s.add(ctx, meetings.Participant{Name: "Ana Souza"})
	count(&after)

	if err != nil || before != after {
		t.Fatalf("error %v, users and memberships went from %d to %d", err, before, after)
	}
}

func TestIntegrationAnInternalParticipantMustBeAnActiveMembershipOfTheOrganization(t *testing.T) {
	ctx := context.Background()
	s := newParticipantSetting(ctx, t)
	cases := map[string]directory.MembershipID{
		"another Organization": directory.MembershipID(s.second.membership),
		"unknown":              directory.MembershipID(uuid.NewString()),
		"suspended":            s.colleague(ctx, t, "suspended"),
		"ended":                s.colleague(ctx, t, "ended"),
	}

	for name, membership := range cases {
		err := s.add(ctx, meetings.Participant{Membership: membership})
		if !errors.Is(err, meetings.ErrParticipantNotFound) {
			t.Errorf("%s: error %v, want ErrParticipantNotFound", name, err)
		}
	}
	listed, _ := s.store.ListParticipants(ctx, s.meeting.Organization, s.meeting.ID)
	if len(listed) != 0 {
		t.Fatalf("stored %+v", listed)
	}
}

func TestIntegrationAddingAnInternalParticipantTwiceChangesNothing(t *testing.T) {
	ctx := context.Background()
	s := newParticipantSetting(ctx, t)
	colleague := s.colleague(ctx, t, "active")

	first, second := s.add(ctx, meetings.Participant{Membership: colleague}), s.add(ctx, meetings.Participant{Membership: colleague})
	listed, _ := s.store.ListParticipants(ctx, s.meeting.Organization, s.meeting.ID)

	if first != nil || second != nil || len(listed) != 1 {
		t.Fatalf("errors %v and %v, listed %+v", first, second, listed)
	}
}

func TestIntegrationAMeetingHoldsAtMostOneHundredParticipants(t *testing.T) {
	ctx := context.Background()
	s := newParticipantSetting(ctx, t)
	for i := 0; i < meetings.MaxParticipants; i++ {
		if err := s.add(ctx, meetings.Participant{Name: fmt.Sprintf("Convidado %d", i)}); err != nil {
			t.Fatalf("participant %d: %v", i, err)
		}
	}

	external := s.add(ctx, meetings.Participant{Name: "One too many"})
	internal := s.add(ctx, meetings.Participant{Membership: s.colleague(ctx, t, "active")})

	if !errors.Is(external, meetings.ErrTooManyParticipants) || !errors.Is(internal, meetings.ErrTooManyParticipants) {
		t.Fatalf("errors %v and %v, want ErrTooManyParticipants", external, internal)
	}
}

func TestIntegrationAnotherOrganizationCannotListOrChangeParticipants(t *testing.T) {
	ctx := context.Background()
	s := newParticipantSetting(ctx, t)
	if err := s.add(ctx, meetings.Participant{Name: "Ana"}); err != nil {
		t.Fatalf("add: %v", err)
	}
	other := organizations.ID(s.second.organization)

	listed, listErr := s.store.ListParticipants(ctx, other, s.meeting.ID)
	_, addErr := s.store.AddParticipant(ctx, other, s.meeting.ID, meetings.Participant{Name: "Intruder"}, storeNow(), auditChange(s))
	member, memberErr := s.store.IsParticipant(ctx, other, s.meeting.ID, directory.MembershipID(s.second.membership))

	if listErr != nil || len(listed) != 0 || member || memberErr != nil {
		t.Fatalf("listed %+v (%v), member %v (%v)", listed, listErr, member, memberErr)
	}
	if !errors.Is(addErr, meetings.ErrMeetingNotFound) {
		t.Fatalf("add error %v, want ErrMeetingNotFound", addErr)
	}
	after, _ := s.store.ListParticipants(ctx, s.meeting.Organization, s.meeting.ID)
	if len(after) != 1 {
		t.Fatalf("participants changed: %+v", after)
	}
}

func TestIntegrationParticipantStoresReportAnUnavailableDatabase(t *testing.T) {
	store, _ := newStoreWithAdmin(context.Background(), t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	organization, meeting := organizations.ID(uuid.NewString()), meetings.MeetingID(uuid.NewString())

	_, addErr := store.AddParticipant(ctx, organization, meeting, meetings.Participant{Name: "Ana"}, storeNow(), audit.MeetingRecord{})
	_, listErr := store.ListParticipants(ctx, organization, meeting)
	_, memberErr := store.IsParticipant(ctx, organization, meeting, "x")

	for name, err := range map[string]error{"add": addErr, "list": listErr, "is": memberErr} {
		if err == nil || errors.Is(err, meetings.ErrMeetingNotFound) {
			t.Errorf("%s: error %v, want a database failure", name, err)
		}
	}
}
