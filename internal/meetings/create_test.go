package meetings_test

import (
	"context"
	"crypto/rand"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const (
	organization organizations.ID           = "8f14e45f-ceea-467f-a0e6-9f0f5d6a1b2c"
	department   organizations.DepartmentID = "2c26b46b-68ff-4c5d-9c7a-0a6c5d1f7e11"
)

func actingMember() organizations.Member {
	return organizations.Member{User: "5d41402a-bc4b-4a76-b9d3-9f0f5d6a1b2c", Organization: organization}
}

func now() time.Time { return time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC) }

type fakeClock struct{}

func (fakeClock) Now() time.Time { return now() }

type fakeActors struct {
	actor meetings.Actor
	err   error
}

func (f fakeActors) MeetingActor(context.Context, organizations.Member) (meetings.Actor, error) {
	return f.actor, f.err
}

type fakeStore struct {
	created       []meetings.NewMeeting
	updates       []meetings.MeetingUpdate
	cancellations []meetings.MeetingCancellation
	stored        map[meetings.MeetingID]meetings.Meeting
	err           error
	changeErr     error

	participants   map[meetings.MeetingID][]meetings.Participant
	participantErr error
	changes        []audit.Record

	started  []meetings.NewRecording
	startErr error
	pauseRecorder
}

func (f *fakeStore) CreateMeeting(_ context.Context, meeting meetings.NewMeeting) (meetings.Meeting, error) {
	if f.err != nil {
		return meetings.Meeting{}, f.err
	}
	f.created = append(f.created, meeting)
	return meetings.Meeting{
		ID: meeting.ID, Organization: meeting.Organization, Department: meeting.Department, Organizer: meeting.Organizer,
		Title: meeting.Title, Agenda: meeting.Agenda, ScheduledAt: meeting.ScheduledAt, Status: meetings.StatusScheduled,
		TimeZone: "America/Sao_Paulo", Confidential: meeting.Confidential,
	}, nil
}

func (f *fakeStore) FindMeeting(_ context.Context, _ organizations.ID, id meetings.MeetingID) (meetings.Meeting, error) {
	if f.err != nil {
		return meetings.Meeting{}, f.err
	}
	found, ok := f.stored[id]
	if !ok {
		return meetings.Meeting{}, meetings.ErrMeetingNotFound
	}
	return found, nil
}

func (f *fakeStore) ListMeetings(context.Context, organizations.ID) ([]meetings.Meeting, error) {
	if f.err != nil {
		return nil, f.err
	}
	all := make([]meetings.Meeting, 0, len(f.stored))
	for _, m := range f.stored {
		all = append(all, m)
	}
	return all, nil
}

func newService(actors fakeActors, store *fakeStore) *meetings.Service {
	return meetings.NewService(meetings.Dependencies{Clock: fakeClock{}, Randomness: rand.Reader, Actors: actors, Store: store, Roster: store, Recording: store})
}

func collaborator() fakeActors {
	return fakeActors{actor: meetings.Actor{
		Membership:  directory.MembershipID(uuid.NewString()),
		Departments: map[organizations.DepartmentID]directory.Role{department: directory.RoleCollaborator},
	}}
}

func TestComponentACollaboratorCreatesAScheduledMeetingWithOnlyATitle(t *testing.T) {
	store := &fakeStore{}
	actors := collaborator()

	created, err := newService(actors, store).Create(context.Background(), actingMember(), organization,
		meetings.Input{Department: string(department), Title: "  Weekly planning  "})

	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if created.Title != "Weekly planning" || created.Status != meetings.StatusScheduled || created.ScheduledAt != nil ||
		created.Organizer != actors.actor.Membership || created.Department != department {
		t.Fatalf("created %+v", created)
	}
	if len(store.created) != 1 || store.created[0].CreatedAt != now() {
		t.Fatalf("stored %+v", store.created)
	}
}

func TestComponentTheScheduledTimeIsStoredInUTCAndReturnedInTheOrganizationTimeZone(t *testing.T) {
	store := &fakeStore{}
	saoPaulo := time.FixedZone("-03", -3*60*60)
	scheduled := time.Date(2026, 12, 10, 9, 30, 0, 0, saoPaulo)

	created, err := newService(collaborator(), store).Create(context.Background(), actingMember(), organization,
		meetings.Input{Department: string(department), Title: "Planning", ScheduledAt: &scheduled})

	if err != nil {
		t.Fatalf("create: %v", err)
	}
	stored := store.created[0].ScheduledAt
	if stored == nil || stored.Location() != time.UTC || !stored.Equal(scheduled) {
		t.Fatalf("stored time %v, want %v in UTC", stored, scheduled.UTC())
	}
	zone, _ := time.LoadLocation("America/Sao_Paulo")
	if created.ScheduledAt == nil || created.ScheduledAt.Location().String() != zone.String() ||
		created.ScheduledAt.Hour() != 9 {
		t.Fatalf("returned time %v, want 09:30 in America/Sao_Paulo", created.ScheduledAt)
	}
}

func TestComponentACreationThatBreaksALimitIsRefusedWithTheLimitStated(t *testing.T) {
	cases := map[string]struct {
		input meetings.Input
		want  error
	}{
		"empty title":      {meetings.Input{Title: "   "}, meetings.ErrInvalidTitle},
		"long title":       {meetings.Input{Title: strings.Repeat("a", 201)}, meetings.ErrInvalidTitle},
		"long agenda":      {meetings.Input{Title: "Ok", Agenda: strings.Repeat("a", 10001)}, meetings.ErrInvalidAgenda},
		"multibyte title":  {meetings.Input{Title: strings.Repeat("é", 201)}, meetings.ErrInvalidTitle},
		"unknown location": {meetings.Input{Title: "Ok", Department: "not-an-id"}, organizations.ErrDepartmentNotFound},
	}
	for name, c := range cases {
		store := &fakeStore{}
		input := c.input
		if input.Department == "" {
			input.Department = string(department)
		}
		_, err := newService(collaborator(), store).Create(context.Background(), actingMember(), organization, input)
		if !errors.Is(err, c.want) || len(store.created) != 0 {
			t.Errorf("%s: error %v, stored %d", name, err, len(store.created))
		}
	}
}

func TestComponentTheLimitsAreInclusive(t *testing.T) {
	store := &fakeStore{}

	_, err := newService(collaborator(), store).Create(context.Background(), actingMember(), organization, meetings.Input{
		Department: string(department), Title: strings.Repeat("é", 200), Agenda: strings.Repeat("é", 10000),
	})

	if err != nil {
		t.Fatalf("a title of 200 and an agenda of 10,000 characters must be accepted: %v", err)
	}
}

func TestComponentCreationIsRefusedToEveryoneThePolicyDenies(t *testing.T) {
	reader := fakeActors{actor: meetings.Actor{Membership: "reader",
		Departments: map[organizations.DepartmentID]directory.Role{department: directory.RoleDepartmentReader}}}
	cases := map[string]struct {
		actors fakeActors
		member organizations.Member
		target organizations.ID
		want   error
	}{
		"department reader":       {reader, actingMember(), organization, meetings.ErrAccessDenied},
		"no active organization":  {collaborator(), organizations.Member{User: actingMember().User}, organization, organizations.ErrActiveOrganizationRequired},
		"another organization":    {collaborator(), actingMember(), organizations.ID(uuid.NewString()), organizations.ErrNotFound},
		"actor lookup failure":    {fakeActors{err: errors.New("down")}, actingMember(), organization, nil},
		"unknown membership only": {fakeActors{}, actingMember(), organization, meetings.ErrAccessDenied},
	}
	for name, c := range cases {
		store := &fakeStore{}
		_, err := newService(c.actors, store).Create(context.Background(), c.member, c.target,
			meetings.Input{Department: string(department), Title: "Planning"})
		if err == nil || c.want != nil && !errors.Is(err, c.want) || len(store.created) != 0 {
			t.Errorf("%s: error %v, stored %d", name, err, len(store.created))
		}
	}
}

func TestComponentAStoreFailureIsReturnedWrapped(t *testing.T) {
	store := &fakeStore{err: meetings.ErrDepartmentInactive}

	_, err := newService(collaborator(), store).Create(context.Background(), actingMember(), organization,
		meetings.Input{Department: string(department), Title: "Planning"})

	if !errors.Is(err, meetings.ErrDepartmentInactive) {
		t.Fatalf("error %v, want the inactive Department refusal", err)
	}
}

func TestComponentTheOrganizerMarksAMeetingAsConfidentialAndItIsStoredAsOne(t *testing.T) {
	store := &fakeStore{}

	created, err := newService(collaborator(), store).Create(context.Background(), actingMember(), organization,
		meetings.Input{Department: string(department), Title: "Layoffs", Confidential: true})

	if err != nil || !created.Confidential || len(store.created) != 1 || !store.created[0].Confidential {
		t.Fatalf("created %+v stored %+v, error %v, want a Confidential Meeting", created, store.created, err)
	}
}

func TestComponentAMeetingIsNotConfidentialUnlessTheOrganizerSaysSo(t *testing.T) {
	store := &fakeStore{}

	created, err := newService(collaborator(), store).Create(context.Background(), actingMember(), organization,
		meetings.Input{Department: string(department), Title: "Weekly"})

	if err != nil || created.Confidential || store.created[0].Confidential {
		t.Fatalf("created %+v, error %v, want a normal meeting", created, err)
	}
}
