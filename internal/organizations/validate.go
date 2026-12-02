package organizations

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	_ "time/tzdata"
)

const (
	maxNameCharacters = 120
	maxCodeCharacters = 20
	localTimeZone     = "Local"
)

func parseName(raw string) (string, error) {
	return parseText(raw, maxNameCharacters, ErrInvalidName)
}

func parseText(raw string, longest int, invalid error) (string, error) {
	text := strings.TrimSpace(raw)
	if text == "" || utf8.RuneCountInString(text) > longest {
		return "", invalid
	}
	return text, nil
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

func parseDepartment(input DepartmentInput) (DepartmentInput, error) {
	name, err := parseText(input.Name, maxNameCharacters, ErrInvalidDepartmentName)
	if err != nil {
		return DepartmentInput{}, err
	}
	code := strings.TrimSpace(input.Code)
	if utf8.RuneCountInString(code) > maxCodeCharacters {
		return DepartmentInput{}, ErrInvalidDepartmentCode
	}
	return DepartmentInput{Name: name, Code: code}, nil
}

// ParseDepartmentID returns raw as a DepartmentID, or ErrDepartmentNotFound unless it is a
// canonical identifier.
func ParseDepartmentID(raw string) (DepartmentID, error) {
	if !isCanonicalID(raw) {
		return "", ErrDepartmentNotFound
	}
	return DepartmentID(raw), nil
}

func isCanonicalID(raw string) bool {
	parsed, err := uuid.Parse(raw)
	return err == nil && parsed.String() == raw
}
