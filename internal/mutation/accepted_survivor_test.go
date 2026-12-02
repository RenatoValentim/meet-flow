package mutation

import (
	"slices"
	"strings"
	"testing"
)

const (
	acceptedHeaderLine = "file\tmutator\tsource\treason\n"
	acceptedLine       = "a/a.go\tCONDITIONALS_BOUNDARY\tif x < y {\tno test can tell them apart\n"
)

func TestParseAcceptedSurvivorsReadsEveryEntry(t *testing.T) {
	got, err := ParseAcceptedSurvivors(strings.NewReader(acceptedHeaderLine + acceptedLine))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	want := []AcceptedSurvivor{{
		File: "a/a.go", Mutator: "CONDITIONALS_BOUNDARY", Source: "if x < y {", Reason: "no test can tell them apart",
	}}
	if !slices.Equal(got, want) {
		t.Fatalf("accepted = %+v, want %+v", got, want)
	}
}

func TestParseAcceptedSurvivorsAllowsAnEmptyList(t *testing.T) {
	got, err := ParseAcceptedSurvivors(strings.NewReader(acceptedHeaderLine))

	if err != nil || len(got) != 0 {
		t.Fatalf("accepted = %+v, error = %v", got, err)
	}
}

func TestParseAcceptedSurvivorsRejectsMalformedLists(t *testing.T) {
	cases := map[string]string{
		"no header":      acceptedLine,
		"missing column": acceptedHeaderLine + "a/a.go\tCONDITIONALS_BOUNDARY\tif x < y {\n",
		"no reason":      acceptedHeaderLine + "a/a.go\tCONDITIONALS_BOUNDARY\tif x < y {\t\n",
		"no source":      acceptedHeaderLine + "a/a.go\tCONDITIONALS_BOUNDARY\t\tbecause\n",
		"no mutator":     acceptedHeaderLine + "a/a.go\t\tif x < y {\tbecause\n",
		"no file":        acceptedHeaderLine + "\tCONDITIONALS_BOUNDARY\tif x < y {\tbecause\n",
		"duplicate":      acceptedHeaderLine + acceptedLine + acceptedLine,
	}
	for name, list := range cases {
		if _, err := ParseAcceptedSurvivors(strings.NewReader(list)); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}
