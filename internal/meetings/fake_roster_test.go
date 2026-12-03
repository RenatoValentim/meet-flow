package meetings_test

import (
	"context"
	"errors"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

func (f *fakeStore) AddParticipant(_ context.Context, _ organizations.ID, id meetings.MeetingID, participant meetings.Participant, _ time.Time) error {
	if f.err != nil || f.participantErr != nil {
		return errors.Join(f.err, f.participantErr)
	}
	if f.participants == nil {
		f.participants = map[meetings.MeetingID][]meetings.Participant{}
	}
	f.participants[id] = append(f.participants[id], participant)
	return nil
}

func (f *fakeStore) ListParticipants(_ context.Context, _ organizations.ID, id meetings.MeetingID) ([]meetings.Participant, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.participants[id], nil
}

func (f *fakeStore) IsParticipant(_ context.Context, _ organizations.ID, id meetings.MeetingID, membership directory.MembershipID) (bool, error) {
	if f.err != nil {
		return false, f.err
	}
	for _, p := range f.participants[id] {
		if p.Membership == membership {
			return true, nil
		}
	}
	return false, nil
}
