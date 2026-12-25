package transcripts

const lettersInAlphabet = 26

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
