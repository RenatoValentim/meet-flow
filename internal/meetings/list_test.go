package meetings_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const (
	listedDepartment organizations.DepartmentID = "3c26b46b-68ff-4c5d-9c7a-0a6c5d1f7e22"
	listedOrganizer  directory.MembershipID     = "someone-else"
)

func meetingStoredAt(department organizations.DepartmentID, organizer directory.MembershipID, createdAt time.Time) meetings.Meeting {
	return meetings.Meeting{
		ID: meetings.MeetingID(uuid.NewString()), Organization: organization, Department: department,
		Organizer: organizer, Title: "Planning", Status: meetings.StatusScheduled, TimeZone: "UTC", CreatedAt: createdAt,
	}
}

func storeOf(all ...meetings.Meeting) *fakeStore {
	stored := map[meetings.MeetingID]meetings.Meeting{}
	for _, m := range all {
		stored[m.ID] = m
	}
	return &fakeStore{stored: stored}
}

func TestComponentEveryListedMeetingIsReadableAndEveryReadableMeetingIsListed(t *testing.T) {
	base := now()
	all := []meetings.Meeting{
		meetingStoredAt(department, listedOrganizer, base),
		meetingStoredAt(listedDepartment, listedOrganizer, base.Add(time.Hour)),
		meetingStoredAt(listedDepartment, "actor", base.Add(2*time.Hour)),
		meetingStoredAt(department, "actor", base.Add(3*time.Hour)),
		meetingStoredAt(listedDepartment, listedOrganizer, base.Add(4*time.Hour)),
		meetingStoredAt(department, listedOrganizer, base.Add(5*time.Hour)),
	}
	all[5].Confidential = true
	store := storeOf(all...)
	store.participants = map[meetings.MeetingID][]meetings.Participant{all[4].ID: {{Membership: "actor"}}}
	actors := map[string]meetings.Actor{
		"collaborator": {Membership: "actor", Departments: map[organizations.DepartmentID]directory.Role{department: directory.RoleCollaborator}},
		"manager":      {Membership: "actor", Departments: map[organizations.DepartmentID]directory.Role{department: directory.RoleDepartmentManager}},
		"auditor":      {Membership: "actor", OrganizationAuditor: true},
		"nothing":      {Membership: "actor"},
		"nobody":       {},
	}
	for name, actor := range actors {
		service := newService(fakeActors{actor: actor}, store)
		listed, err := service.List(context.Background(), actingMember(), organization, meetings.Filter{})
		if err != nil {
			t.Fatalf("%s: list: %v", name, err)
		}
		isListed := map[meetings.MeetingID]bool{}
		for _, m := range listed {
			isListed[m.ID] = true
		}
		for _, m := range all {
			_, readErr := service.Read(context.Background(), actingMember(), organization, string(m.ID))
			if errors.Is(readErr, meetings.ErrMeetingNotFound) == isListed[m.ID] {
				t.Errorf("%s: meeting %s listed = %v, read error = %v", name, m.ID, isListed[m.ID], readErr)
			}
		}
	}
}

func TestComponentMeetingsAreListedNewestFirstAndFilteredByDepartment(t *testing.T) {
	base := now()
	oldest := meetingStoredAt(department, "actor", base)
	middle := meetingStoredAt(listedDepartment, "actor", base.Add(time.Hour))
	newest := meetingStoredAt(department, "actor", base.Add(2*time.Hour))
	service := newService(fakeActors{actor: meetings.Actor{Membership: "actor", OrganizationAuditor: true}}, storeOf(middle, oldest, newest))

	all, _ := service.List(context.Background(), actingMember(), organization, meetings.Filter{})
	filtered, _ := service.List(context.Background(), actingMember(), organization, meetings.Filter{Department: string(department)})
	unknown, err := service.List(context.Background(), actingMember(), organization, meetings.Filter{Department: "saude"})

	if len(all) != 3 || all[0].ID != newest.ID || all[1].ID != middle.ID || all[2].ID != oldest.ID {
		t.Errorf("unfiltered order %+v", all)
	}
	if len(filtered) != 2 || filtered[0].ID != newest.ID || filtered[1].ID != oldest.ID {
		t.Errorf("filtered %+v", filtered)
	}
	if err != nil || len(unknown) != 0 {
		t.Errorf("unknown Department: %v, %v", unknown, err)
	}
}

func TestComponentListingChecksTheOrganizationAndReportsFailures(t *testing.T) {
	cases := map[string]struct {
		service *meetings.Service
		member  organizations.Member
		target  organizations.ID
		want    error
	}{
		"no active organization": {newService(collaborator(), storeOf()), organizations.Member{User: actingMember().User}, organization, organizations.ErrActiveOrganizationRequired},
		"another organization":   {newService(collaborator(), storeOf()), actingMember(), organizations.ID(uuid.NewString()), organizations.ErrNotFound},
		"store failure":          {newService(collaborator(), &fakeStore{err: errors.New("down")}), actingMember(), organization, nil},
	}
	for name, c := range cases {
		_, err := c.service.List(context.Background(), c.member, c.target, meetings.Filter{})
		if err == nil || c.want != nil && !errors.Is(err, c.want) {
			t.Errorf("%s: error %v", name, err)
		}
	}
}
