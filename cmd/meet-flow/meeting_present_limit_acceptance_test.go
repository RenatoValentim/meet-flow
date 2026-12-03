package main

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

const tooManyPresent = "too_many_present"

func TestAcceptanceMarkingMoreThanTheParticipantLimitPresentSaysSoAndStartsNothing(t *testing.T) {
	s := newMeetingSetting(t)
	id := s.m.createMeeting(s.collaborator.session, s.health, planningMeeting).field(t, "id")
	notice := s.publishOwnNotice(t, "Gravacao")
	ids := make([]string, 101)
	for i := range ids {
		ids[i] = uuid.NewString()
	}

	res := s.m.startRecording(s.collaborator.session, id, `{"notice_id":"`+notice+`","present":["`+strings.Join(ids, `","`)+`"]}`)

	if res.status != http.StatusBadRequest || res.errorCode(t) != tooManyPresent || !strings.Contains(string(res.body), "100") {
		t.Fatalf("%d %s", res.status, res.body)
	}
	if read := s.m.readMeeting(s.collaborator.session, id); read.field(t, "status") != "scheduled" {
		t.Fatalf("a refused start changed the meeting: %s", read.body)
	}
}
