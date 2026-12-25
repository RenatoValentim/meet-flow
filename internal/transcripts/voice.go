package transcripts

import "errors"

const (
	lettersInAlphabet = 26
	maxLabelLength    = 4
)

// ErrVoiceNotFound means the Transcript has no such voice, or is not ready.
var ErrVoiceNotFound = errors.New("voice not found")

// Voice is a speaker told apart from the others within one meeting, numbered from 1 in the order they are
// first heard.
type Voice int

// Label returns the letters a voice is shown with: A for the first, Z for the twenty-sixth, then AA.
func (v Voice) Label() string {
	label := ""
	for rest := int(v); rest > 0; rest = (rest - 1) / lettersInAlphabet {
		label = string(rune('A'+(rest-1)%lettersInAlphabet)) + label
	}
	return label
}

// ParseVoice returns the voice shown with label, or ErrVoiceNotFound when no voice is shown that way.
func ParseVoice(label string) (Voice, error) {
	if label == "" || len(label) > maxLabelLength {
		return 0, ErrVoiceNotFound
	}
	number := 0
	for _, letter := range label {
		if letter < 'A' || letter > 'Z' {
			return 0, ErrVoiceNotFound
		}
		number = number*lettersInAlphabet + int(letter-'A') + 1
	}
	return Voice(number), nil
}
