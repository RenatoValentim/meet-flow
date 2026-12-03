package meetings

import (
	"strings"
	"time"
	"unicode/utf8"
)

const (
	maxTitleLength  = 200
	maxAgendaLength = 10000
)

func parseTitle(raw string) (string, error) {
	title := strings.TrimSpace(raw)
	if title == "" || utf8.RuneCountInString(title) > maxTitleLength {
		return "", ErrInvalidTitle
	}
	return title, nil
}

func parseAgenda(raw string) (string, error) {
	agenda := strings.TrimSpace(raw)
	if utf8.RuneCountInString(agenda) > maxAgendaLength {
		return "", ErrInvalidAgenda
	}
	return agenda, nil
}

func inUTC(scheduled *time.Time) *time.Time {
	if scheduled == nil {
		return nil
	}
	utc := scheduled.UTC()
	return &utc
}

func inOrganizationZone(meeting Meeting) (Meeting, error) {
	if meeting.ScheduledAt == nil {
		return meeting, nil
	}
	zone, err := time.LoadLocation(meeting.TimeZone)
	if err != nil {
		return Meeting{}, err
	}
	local := meeting.ScheduledAt.In(zone)
	meeting.ScheduledAt = &local
	return meeting, nil
}
