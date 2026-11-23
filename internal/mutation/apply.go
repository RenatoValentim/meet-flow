package mutation

import (
	"fmt"
	"strings"
)

// Apply returns source with Original replaced by Mutated. It returns an error unless Original
// occurs exactly once.
func (m Mutant) Apply(source string) (string, error) {
	if found := strings.Count(source, m.Original); found != 1 {
		return "", fmt.Errorf("mutant %q: original text found %d times in %s, want 1", m.ID, found, m.File)
	}
	return strings.Replace(source, m.Original, m.Mutated, 1), nil
}
