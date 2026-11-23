package organizations

import (
	"strings"
	"time"
	"unicode/utf8"

	_ "time/tzdata"
)

const (
	maxNameCharacters = 120
	localTimeZone     = "Local"
)

func parseName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" || utf8.RuneCountInString(name) > maxNameCharacters {
		return "", ErrInvalidName
	}
	return name, nil
}

func parseTimeZone(raw string) (string, error) {
	if raw == "" || raw == localTimeZone {
		return "", ErrInvalidTimeZone
	}
	if _, err := time.LoadLocation(raw); err != nil {
		return "", ErrInvalidTimeZone
	}
	return raw, nil
}
