package mutation_test

import (
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/mutation"
)

func TestApplyReplacesTheSingleOccurrence(t *testing.T) {
	mutant := mutation.Mutant{ID: "a", Original: "a > $2", Mutated: "a >= $2"}

	got, err := mutant.Apply("SELECT 1 WHERE a > $2")
	if err != nil {
		t.Fatalf("apply: %v", err)
	}

	if got != "SELECT 1 WHERE a >= $2" {
		t.Fatalf("mutated source = %q", got)
	}
}

func TestApplyRefusesAMissingOrRepeatedOriginal(t *testing.T) {
	mutant := mutation.Mutant{ID: "a", Original: "needle", Mutated: "other"}

	for _, source := range []string{"no match here", "needle and needle"} {
		if _, err := mutant.Apply(source); err == nil {
			t.Fatalf("Apply(%q): want an error", source)
		}
	}
}
