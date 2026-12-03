package meetings_test

import (
	"context"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
)

func TestComponentAnEditThatRepeatsTheScheduledTimeInAnotherZoneStoresNothing(t *testing.T) {
	store, stored := storedMeeting("organizer")
	same := stored.ScheduledAt.In(time.FixedZone("-03", -3*60*60))

	_, err := newService(manager(), store).Edit(context.Background(), actingMember(), organization, string(stored.ID),
		meetings.Changes{Schedule: &meetings.Schedule{At: &same}})

	if err != nil || len(store.updates) != 0 {
		t.Fatalf("error %v, updates %d", err, len(store.updates))
	}
}
