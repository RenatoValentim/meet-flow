package main

import (
	"path/filepath"
	"strings"
	"testing"
)

const (
	survivorSource = "package alpha\n\nfunc f(x, y int) bool {\n\treturn x < y\n}\n"
	survivorReport = `{"files":[{"file_name":"alpha.go","mutations":[{"type":"CONDITIONALS_BOUNDARY","status":"LIVED","line":4,"column":11}]}]}`
	acceptedList   = "file\tmutator\tsource\treason\ninternal/alpha/alpha.go\tCONDITIONALS_BOUNDARY\treturn x < y\tequivalent\n"
)

func survivorFixture(t *testing.T) (string, string, mutationPlan) {
	t.Helper()
	root, work := t.TempDir(), t.TempDir()
	writeFile(t, root, "internal/alpha/alpha.go", survivorSource)
	writeFile(t, work, filepath.Base(gremlinsReportPath(work, 0)), survivorReport)
	return root, work, mutationPlan{mode: modeRoutine, targets: []string{"./internal/alpha"}}
}

func TestSurvivorCheckFailsOnAnUnacceptedSurvivor(t *testing.T) {
	root, work, plan := survivorFixture(t)

	err := checkSurvivors(root, plan, work)

	if err == nil || !strings.Contains(err.Error(), "internal/alpha/alpha.go:4") {
		t.Fatalf("error = %v, want the survivor located", err)
	}
	if !strings.Contains(err.Error(), acceptedSurvivorsPath) {
		t.Fatalf("error = %v, want the next step", err)
	}
}

func TestSurvivorCheckPassesWithARecordedEquivalentMutant(t *testing.T) {
	root, work, plan := survivorFixture(t)
	writeFile(t, root, acceptedSurvivorsPath, acceptedList)

	if err := checkSurvivors(root, plan, work); err != nil {
		t.Fatalf("check: %v", err)
	}
}

func TestSurvivorCheckFailsAFullRunOnAnUnacceptedSurvivor(t *testing.T) {
	root, work, plan := survivorFixture(t)
	plan.mode = modeFull

	err := checkSurvivors(root, plan, work)

	if err == nil || !strings.Contains(err.Error(), "internal/alpha/alpha.go:4") {
		t.Fatalf("error = %v, want the survivor located", err)
	}
}

func TestSurvivorCheckAcceptsATargetWithNoReport(t *testing.T) {
	root, _, plan := survivorFixture(t)

	if err := checkSurvivors(root, plan, t.TempDir()); err != nil {
		t.Fatalf("check: %v", err)
	}
}

func TestSurvivorCheckRejectsAMalformedAcceptedList(t *testing.T) {
	root, work, plan := survivorFixture(t)
	writeFile(t, root, acceptedSurvivorsPath, "wrong header\n")

	if err := checkSurvivors(root, plan, work); err == nil {
		t.Fatal("want an error")
	}
}

func TestCatalogVerifyFailsOnAStaleAcceptedSurvivor(t *testing.T) {
	root := catalogRepository(t, "const q = `SELECT 1`\n", "one\t"+storeFile+"\tSELECT 1\tSELECT 2\n")
	writeFile(t, root, acceptedSurvivorsPath, "file\tmutator\tsource\treason\n"+storeFile+"\tCONDITIONALS_BOUNDARY\tgone line\tequivalent\n")

	code, _, stderr := invoke(t, root, "catalog-verify")

	if code == exitOK || !strings.Contains(stderr, "gone line") {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
}
