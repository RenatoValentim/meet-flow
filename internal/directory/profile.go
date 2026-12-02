package directory

import (
	"strings"
	"unicode/utf8"
)

const maxProfileLength = 120

// AccountInput is what an invited person provides to create their login and Membership profile.
type AccountInput struct {
	Name         string
	JobTitle     string
	Password     string
	SecondFactor string
}

func parseName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" || utf8.RuneCountInString(name) > maxProfileLength {
		return "", ErrInvalidName
	}
	return name, nil
}

func parseJobTitle(raw string) (string, error) {
	title := strings.TrimSpace(raw)
	if utf8.RuneCountInString(title) > maxProfileLength {
		return "", ErrInvalidJobTitle
	}
	return title, nil
}
