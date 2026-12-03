package postgres_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
	"github.com/RenatoValentim/meet-flow/internal/postgres"
)

func newMeetingFor(owner tenant) meetings.NewMeeting {
	scheduled := time.Date(2026, 12, 10, 12, 30, 0, 0, time.UTC)
	return meetings.NewMeeting{
		ID: meetings.MeetingID(uuid.NewString()), Organization: organizations.ID(owner.organization),
		Department: organizations.DepartmentID(owner.department), Organizer: directory.MembershipID(owner.membership),
		Title: "Planning", Agenda: "Budget", ScheduledAt: &scheduled, CreatedAt: storeNow(),
	}
}

func TestIntegrationAMeetingIsStoredScheduledAndReadBackWithTheOrganizationTimeZone(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)
	store := postgres.NewStore(f.database.restricted)
	meeting := newMeetingFor(f.first)

	created, err := store.CreateMeeting(ctx, meeting)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	found, err := store.FindMeeting(ctx, meeting.Organization, meeting.ID)
	if err != nil {
		t.Fatalf("find: %v", err)
	}

	for _, got := range []meetings.Meeting{created, found} {
		if got.ID != meeting.ID || got.Organization != meeting.Organization || got.Department != meeting.Department ||
			got.Organizer != meeting.Organizer || got.Title != "Planning" || got.Agenda != "Budget" ||
			got.Status != meetings.StatusScheduled || got.TimeZone != "UTC" ||
			got.ScheduledAt == nil || !got.ScheduledAt.Equal(*meeting.ScheduledAt) {
			t.Errorf("meeting %+v, want %+v scheduled", got, meeting)
		}
	}
}

func TestIntegrationAMeetingWithoutATimeIsStoredWithoutOne(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)
	store := postgres.NewStore(f.database.restricted)
	meeting := newMeetingFor(f.first)
	meeting.ScheduledAt, meeting.Agenda = nil, ""

	created, err := store.CreateMeeting(ctx, meeting)

	if err != nil || created.ScheduledAt != nil || created.Agenda != "" {
		t.Fatalf("created %+v, error %v", created, err)
	}
}

func TestIntegrationAnotherOrganizationCannotFindAMeeting(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)
	store := postgres.NewStore(f.database.restricted)
	meeting := newMeetingFor(f.first)
	if _, err := store.CreateMeeting(ctx, meeting); err != nil {
		t.Fatalf("create: %v", err)
	}

	_, err := store.FindMeeting(ctx, organizations.ID(f.second.organization), meeting.ID)

	if !errors.Is(err, meetings.ErrMeetingNotFound) {
		t.Fatalf("error %v, want ErrMeetingNotFound", err)
	}
}

func TestIntegrationAMeetingCannotBeCreatedInAnotherOrganizationsDepartment(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)
	store := postgres.NewStore(f.database.restricted)
	meeting := newMeetingFor(f.first)
	meeting.Department = organizations.DepartmentID(f.second.department)

	_, err := store.CreateMeeting(ctx, meeting)

	if !errors.Is(err, meetings.ErrDepartmentInactive) {
		t.Fatalf("error %v, want the Department to count as unavailable", err)
	}
}

func TestIntegrationAMeetingCannotBeCreatedInAnInactiveDepartment(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)
	store := postgres.NewStore(f.database.restricted)
	if _, err := f.database.owner.Exec(ctx, `UPDATE departments SET status = 'inactive' WHERE id = $1`, f.first.department); err != nil {
		t.Fatalf("inactivate: %v", err)
	}

	_, err := store.CreateMeeting(ctx, newMeetingFor(f.first))

	if !errors.Is(err, meetings.ErrDepartmentInactive) {
		t.Fatalf("error %v, want ErrDepartmentInactive", err)
	}
}

func TestIntegrationAnUnknownOrganizerCannotCreateAMeeting(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)
	store := postgres.NewStore(f.database.restricted)
	meeting := newMeetingFor(f.first)
	meeting.Organizer = directory.MembershipID(f.second.membership)

	if _, err := store.CreateMeeting(ctx, meeting); err == nil {
		t.Fatal("the Meeting Organizer must be a Membership of the Organization")
	}
}

func TestIntegrationTheMeetingActorIsTheCurrentMembershipOfTheUser(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)
	store := postgres.NewStore(f.database.restricted)
	member := organizations.Member{User: identity.UserID(f.second.user), Organization: organizations.ID(f.second.organization)}

	actor, err := store.MeetingActor(ctx, member)

	if err != nil {
		t.Fatalf("actor: %v", err)
	}
	if string(actor.Membership) != f.second.membership || actor.OrganizationAuditor ||
		actor.Departments[organizations.DepartmentID(f.second.department)] != directory.RoleCollaborator {
		t.Fatalf("actor %+v", actor)
	}
}

func TestIntegrationAnAuditorIsRecognizedAndAUserOfAnotherOrganizationHoldsNothing(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)
	store := postgres.NewStore(f.database.restricted)
	if _, err := f.database.owner.Exec(ctx, `DELETE FROM department_assignments WHERE membership_id = $1`, f.first.membership); err != nil {
		t.Fatalf("leave the Department: %v", err)
	}
	if _, err := f.database.owner.Exec(ctx, `UPDATE memberships SET organization_role = 'organization_auditor' WHERE id = $1`, f.first.membership); err != nil {
		t.Fatalf("make auditor: %v", err)
	}

	auditor, err := store.MeetingActor(ctx, organizations.Member{
		User: identity.UserID(f.first.user), Organization: organizations.ID(f.first.organization)})
	stranger, strangerErr := store.MeetingActor(ctx, organizations.Member{
		User: identity.UserID(f.first.user), Organization: organizations.ID(f.second.organization)})

	if err != nil || !auditor.OrganizationAuditor {
		t.Fatalf("auditor %+v, error %v", auditor, err)
	}
	if strangerErr != nil || stranger.Membership != "" || len(stranger.Departments) != 0 {
		t.Fatalf("stranger %+v, error %v", stranger, strangerErr)
	}
}

func TestIntegrationTheMeetingActorIsTheUsersOwnMembershipNotAColleaguesOne(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)
	store := postgres.NewStore(f.database.restricted)
	colleague, membership := uuid.NewString(), uuid.NewString()
	tag, err := f.database.owner.Exec(ctx, seedUser, colleague, "colleague@exemplo.example")
	requireExec(t, tag, err)
	tag, err = f.database.owner.Exec(ctx, seedMembership, membership, colleague, f.first.organization, storeNow())
	requireExec(t, tag, err)

	actor, err := store.MeetingActor(ctx, organizations.Member{
		User: identity.UserID(colleague), Organization: organizations.ID(f.first.organization)})

	if err != nil || string(actor.Membership) != membership || len(actor.Departments) != 0 {
		t.Fatalf("actor %+v, error %v, want only the colleague's own Membership", actor, err)
	}
}

func TestIntegrationMeetingStoresReportAnUnavailableDatabase(t *testing.T) {
	store, admin := newStoreWithAdmin(context.Background(), t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	organization := organizations.ID(uuid.NewString())

	_, createErr := store.CreateMeeting(ctx, meetings.NewMeeting{Organization: organization})
	_, findErr := store.FindMeeting(ctx, organization, meetings.MeetingID(uuid.NewString()))
	_, actorErr := store.MeetingActor(ctx, organizations.Member{User: admin.UserID, Organization: organization})

	for name, err := range map[string]error{"create": createErr, "find": findErr, "actor": actorErr} {
		if err == nil || errors.Is(err, meetings.ErrMeetingNotFound) || errors.Is(err, meetings.ErrDepartmentInactive) {
			t.Errorf("%s: error %v, want a database failure", name, err)
		}
	}
}

func TestIntegrationAnOrganizationListsOnlyItsOwnMeetingsWithTheirCreationTime(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)
	store := postgres.NewStore(f.database.restricted)
	own, foreign := newMeetingFor(f.first), newMeetingFor(f.second)
	for _, m := range []meetings.NewMeeting{own, foreign} {
		if _, err := store.CreateMeeting(ctx, m); err != nil {
			t.Fatalf("create: %v", err)
		}
	}

	listed, err := store.ListMeetings(ctx, own.Organization)

	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(listed) != 1 || listed[0].ID != own.ID || !listed[0].CreatedAt.Equal(own.CreatedAt) {
		t.Fatalf("listed %+v, want only %s created at %s", listed, own.ID, own.CreatedAt)
	}
}

func TestIntegrationTheConfidentialFlagIsStoredAndReadBack(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)
	store := postgres.NewStore(f.database.restricted)
	confidential, normal := newMeetingFor(f.first), newMeetingFor(f.first)
	confidential.Confidential = true

	for _, meeting := range []meetings.NewMeeting{confidential, normal} {
		created, err := store.CreateMeeting(ctx, meeting)
		if err != nil || created.Confidential != meeting.Confidential {
			t.Fatalf("created %+v, error %v, want confidential = %v", created, err, meeting.Confidential)
		}
		found, err := store.FindMeeting(ctx, meeting.Organization, meeting.ID)
		if err != nil || found.Confidential != meeting.Confidential {
			t.Fatalf("found %+v, error %v, want confidential = %v", found, err, meeting.Confidential)
		}
	}
}
