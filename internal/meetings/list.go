package meetings

import (
	"context"
	"fmt"
	"sort"

	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

// Filter narrows a list of meetings. An empty Department keeps every Department; a Department that
// is not an identifier of the Organization matches nothing.
type Filter struct {
	Department string
}

// List returns the meetings of Organization id that member may read under CanRead, newest first,
// with their scheduled times in the Organization time zone. A meeting member may not read is left
// out, as if it did not exist.
func (s *Service) List(ctx context.Context, member organizations.Member, id organizations.ID, filter Filter) ([]Meeting, error) {
	actor, err := s.actorOf(ctx, member, id)
	if err != nil {
		return nil, err
	}
	stored, err := s.Store.ListMeetings(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("list meetings: %w", err)
	}
	listed := make([]Meeting, 0, len(stored))
	for _, found := range stored {
		if !filter.keeps(found) {
			continue
		}
		readable, err := s.canList(ctx, id, actor, found)
		if err != nil {
			return nil, err
		}
		if !readable {
			continue
		}
		local, err := presented(found)
		if err != nil {
			return nil, err
		}
		listed = append(listed, local)
	}
	sort.Slice(listed, func(i, j int) bool { return newerFirst(listed[i], listed[j]) })
	return listed, nil
}

func (f Filter) keeps(meeting Meeting) bool {
	return f.Department == "" || f.Department == string(meeting.Department)
}

func newerFirst(a, b Meeting) bool {
	if !a.CreatedAt.Equal(b.CreatedAt) {
		return a.CreatedAt.After(b.CreatedAt)
	}
	return a.ID > b.ID
}

func (s *Service) canList(ctx context.Context, id organizations.ID, actor Actor, meeting Meeting) (bool, error) {
	if CanRead(actor, meeting, false) {
		return true, nil
	}
	participant, err := s.isParticipant(ctx, id, meeting.ID, actor)
	if err != nil {
		return false, err
	}
	return CanRead(actor, meeting, participant), nil
}
