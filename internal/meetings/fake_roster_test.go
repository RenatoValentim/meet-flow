package meetings_test

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

func (f *fakeStore) AddParticipant(
	_ context.Context, _ organizations.ID, id meetings.MeetingID, participant meetings.Participant, _ time.Time, change audit.Record,
) (meetings.Participant, error) {
	if f.err != nil || f.participantErr != nil {
		return meetings.Participant{}, errors.Join(f.err, f.participantErr)
	}
	if f.participants == nil {
		f.participants = map[meetings.MeetingID][]meetings.Participant{}
	}
	participant.ID = meetings.ParticipantID(uuid.NewString())
	f.participants[id] = append(f.participants[id], participant)
	f.changes = append(f.changes, change)
	return participant, nil
}

func (f *fakeStore) RemoveParticipant(
	_ context.Context, _ organizations.ID, id meetings.MeetingID, participant meetings.ParticipantID, change audit.Record,
) error {
	if f.err != nil || f.participantErr != nil {
		return errors.Join(f.err, f.participantErr)
	}
	for i, listed := range f.participants[id] {
		if listed.ID == participant {
			f.participants[id] = append(f.participants[id][:i:i], f.participants[id][i+1:]...)
			f.changes = append(f.changes, change)
			return nil
		}
	}
	return meetings.ErrParticipantNotListed
}

func (f *fakeStore) StartRecording(_ context.Context, start meetings.NewRecording) (meetings.Confirmation, error) {
	if f.err != nil || f.startErr != nil {
		return meetings.Confirmation{}, errors.Join(f.err, f.startErr)
	}
	f.started = append(f.started, start)
	return meetings.Confirmation{
		Meeting: start.Meeting, Membership: start.Membership, NoticeID: start.Notice, NoticeVersion: 3,
		NoticeSource: meetings.NoticeSourceOrganization, ConfirmedAt: start.ConfirmedAt, Present: start.Present,
	}, nil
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
