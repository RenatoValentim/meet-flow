package postgres

import (
	"slices"
	"testing"
)

func TestMissingVersionsKeepsEveryVersionAfterAnAppliedOne(t *testing.T) {
	got := missingVersions([]string{"0001.sql", "0002.sql", "0003.sql"}, []string{"0001.sql"})

	if want := []string{"0002.sql", "0003.sql"}; !slices.Equal(got, want) {
		t.Fatalf("missing = %v, want %v", got, want)
	}
}

func TestMissingVersionsIsEmptyWhenAllAreApplied(t *testing.T) {
	got := missingVersions([]string{"0001.sql"}, []string{"0001.sql"})

	if len(got) != 0 {
		t.Fatalf("missing = %v, want none", got)
	}
}
