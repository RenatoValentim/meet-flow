package mutation

import (
	"slices"
	"strings"
	"testing"
)

const (
	boundary = "CONDITIONALS_BOUNDARY"
	negation = "CONDITIONALS_NEGATION"

	sampleSource = "package a\n\nfunc f(x, y int) bool {\n\tif x < y {\n\t\treturn true\n\t}\n\tif x < y {\n\t\treturn false\n\t}\n\tif y > x {\n\t\treturn true\n\t}\n\treturn false\n}\n"
)

func sampleFiles() []SourceFile {
	return []SourceFile{{Path: "a/a.go", Content: sampleSource}}
}

func TestParseSurvivorsKeepsOnlyLivedMutantsWithTheirPackagePath(t *testing.T) {
	report := `{"files":[{"file_name":"a.go","mutations":[
		{"type":"CONDITIONALS_BOUNDARY","status":"LIVED","line":4,"column":7},
		{"type":"CONDITIONALS_NEGATION","status":"KILLED","line":4,"column":7},
		{"type":"INVERT_LOGICAL","status":"NOT VIABLE","line":5,"column":2}
	]}]}`

	got, err := ParseSurvivors(strings.NewReader(report), "a")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	if want := []Survivor{{File: "a/a.go", Line: 4, Mutator: boundary}}; !slices.Equal(got, want) {
		t.Fatalf("survivors = %+v, want %+v", got, want)
	}
}

func TestParseSurvivorsRejectsAMalformedReport(t *testing.T) {
	if _, err := ParseSurvivors(strings.NewReader("not json"), "a"); err == nil {
		t.Fatal("want an error")
	}
}

func TestUnacceptedSurvivorsDropsARecordedEquivalentMutant(t *testing.T) {
	survivors := []Survivor{{File: "a/a.go", Line: 10, Mutator: boundary}}
	accepted := []AcceptedSurvivor{{File: "a/a.go", Mutator: boundary, Source: "if y > x {", Reason: "equivalent"}}

	if got := UnacceptedSurvivors(survivors, accepted, sampleFiles()); len(got) != 0 {
		t.Fatalf("unaccepted = %+v, want none", got)
	}
}

func TestUnacceptedSurvivorsKeepsEverySurvivorThatDoesNotMatch(t *testing.T) {
	accepted := []AcceptedSurvivor{{File: "a/a.go", Mutator: boundary, Source: "if y > x {", Reason: "equivalent"}}
	cases := map[string]Survivor{
		"other mutator": {File: "a/a.go", Line: 10, Mutator: negation},
		"other line":    {File: "a/a.go", Line: 4, Mutator: boundary},
		"other file":    {File: "b/b.go", Line: 10, Mutator: boundary},
		"line too far":  {File: "a/a.go", Line: 999, Mutator: boundary},
		"line zero":     {File: "a/a.go", Line: 0, Mutator: boundary},
	}
	for name, survivor := range cases {
		got := UnacceptedSurvivors([]Survivor{survivor}, accepted, sampleFiles())
		if !slices.Equal(got, []Survivor{survivor}) {
			t.Errorf("%s: unaccepted = %+v, want the survivor", name, got)
		}
	}
}

func TestStaleAcceptedSurvivorsRequiresExactlyOneMatchingLine(t *testing.T) {
	current := AcceptedSurvivor{File: "a/a.go", Mutator: boundary, Source: "if y > x {", Reason: "equivalent"}
	repeated := AcceptedSurvivor{File: "a/a.go", Mutator: boundary, Source: "if x < y {", Reason: "ambiguous"}
	gone := AcceptedSurvivor{File: "a/a.go", Mutator: boundary, Source: "if z {", Reason: "removed"}
	noFile := AcceptedSurvivor{File: "b/b.go", Mutator: boundary, Source: "if y > x {", Reason: "moved"}

	got := StaleAcceptedSurvivors([]AcceptedSurvivor{current, repeated, gone, noFile}, sampleFiles())

	if want := []AcceptedSurvivor{repeated, gone, noFile}; !slices.Equal(got, want) {
		t.Fatalf("stale = %+v, want %+v", got, want)
	}
}
