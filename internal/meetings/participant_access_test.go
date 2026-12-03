package meetings_test

import (
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
)

func TestComponentAParticipantOfAnotherDepartmentReadsButDoesNotChangeParticipants(t *testing.T) {
	request := func(action meetings.Action, participant bool) meetings.AccessRequest {
		return meetings.AccessRequest{Action: action, Department: otherDepartment, Organizer: someoneElse, Participant: participant}
	}
	cases := map[string]struct {
		actor   meetings.Actor
		request meetings.AccessRequest
		want    bool
	}{
		"organizer without a place":  {meetings.Actor{Membership: someoneElse}, request(meetings.ActionAddParticipant, false), false},
		"department manager adds":    {actorOnlyIn(otherDepartment, directory.RoleDepartmentManager), request(meetings.ActionAddParticipant, false), true},
		"participant adds":           {actorIn(directory.RoleDepartmentManager), request(meetings.ActionAddParticipant, true), false},
		"participant of other reads": {actorIn(directory.RoleDepartmentManager), request(meetings.ActionRead, true), true},
		"non participant elsewhere":  {actorIn(directory.RoleDepartmentManager), request(meetings.ActionRead, false), false},
	}
	for name, c := range cases {
		if got := meetings.Allows(c.actor, c.request); got != c.want {
			t.Errorf("%s: allowed = %v, want %v", name, got, c.want)
		}
	}
}
