package meetings_test

import (
	"context"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
)

func (f *fakeStore) UpdateMeeting(_ context.Context, update meetings.MeetingUpdate) (meetings.Meeting, error) {
	if f.changeErr != nil {
		return meetings.Meeting{}, f.changeErr
	}
	f.updates = append(f.updates, update)
	changed := f.stored[update.ID]
	changed.Title, changed.Agenda, changed.ScheduledAt = update.Title, update.Agenda, update.ScheduledAt
	changed.Confidential = update.Confidential
	f.stored[update.ID] = changed
	return changed, nil
}

func (f *fakeStore) CancelMeeting(_ context.Context, cancellation meetings.MeetingCancellation) (meetings.Meeting, error) {
	if f.changeErr != nil {
		return meetings.Meeting{}, f.changeErr
	}
	f.cancellations = append(f.cancellations, cancellation)
	changed := f.stored[cancellation.ID]
	changed.Status = meetings.StatusCancelled
	f.stored[cancellation.ID] = changed
	return changed, nil
}
