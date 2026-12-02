package main

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/mutation"
)

const impactModule = "example.com/app"

func impactListing() string {
	return strings.Join([]string{
		"example.com/app/internal/store\tdatabase/sql",
		"example.com/app/internal/store [example.com/app/internal/store.test]\tdatabase/sql",
		"example.com/app/internal/store.test\tdatabase/sql,example.com/app/internal/store [example.com/app/internal/store.test]",
		"example.com/app/internal/clock.test\tfmt,example.com/app/internal/clock",
		"example.com/app/cmd/server.test\tfmt,example.com/app/internal/store,example.com/app/cmd/server [example.com/app/cmd/server.test]",
	}, "\n") + "\n"
}

func TestImpactListsThePackageItselfFirst(t *testing.T) {
	got := parseTestImpact(impactListing(), impactModule).packagesFor("internal/store/store.go")

	want := []string{"./internal/store", "./cmd/server"}
	if !slices.Equal(got, want) {
		t.Fatalf("packages = %v, want %v", got, want)
	}
}

func TestImpactLeavesOutPackagesThatCannotObserveTheMutant(t *testing.T) {
	got := parseTestImpact(impactListing(), impactModule).packagesFor("internal/clock/clock.go")

	if !slices.Equal(got, []string{"./internal/clock"}) {
		t.Fatalf("packages = %v", got)
	}
}

func TestImpactFallsBackToEveryPackageForAnUnknownFile(t *testing.T) {
	got := parseTestImpact(impactListing(), impactModule).packagesFor("internal/unknown/file.go")

	if !slices.Equal(got, []string{everyPackage}) {
		t.Fatalf("packages = %v", got)
	}
}

func TestImpactMapsAnEmbeddedMigrationToItsPackage(t *testing.T) {
	got := parseTestImpact(impactListing(), impactModule).packagesFor("internal/store/migrations/0001.sql")

	if !slices.Equal(got, []string{"./internal/store", "./cmd/server"}) {
		t.Fatalf("packages = %v", got)
	}
}

func TestStagedVerdictStopsWhenTheOwnPackageKills(t *testing.T) {
	scripted := &scriptedGo{results: []goResult{{1, failedTest}}}

	got := scripted.mutantRun().stagedVerdict(context.Background(), []string{"test"}, []string{"./own", "./other"})

	if got != mutation.Killed || len(scripted.calls) != 1 {
		t.Fatalf("verdict %s after %d runs", got, len(scripted.calls))
	}
	if !slices.Contains(scripted.calls[0], "./own") || slices.Contains(scripted.calls[0], "./other") {
		t.Fatalf("first stage = %v, want only the own package", scripted.calls[0])
	}
}

func TestStagedVerdictRunsDependentsThenSlowTestsBeforeSurvival(t *testing.T) {
	scripted := &scriptedGo{results: []goResult{{0, passedTests}}}

	got := scripted.mutantRun().stagedVerdict(context.Background(), []string{"test"}, []string{"./own", "./other"})

	if got != mutation.Survived || len(scripted.calls) != 3 {
		t.Fatalf("verdict %s after %d runs, want survived after three", got, len(scripted.calls))
	}
	if !slices.Contains(scripted.calls[1], "./other") || slices.Contains(scripted.calls[1], "./own") {
		t.Fatalf("second stage = %v, want the dependents", scripted.calls[1])
	}
	slow := strings.Join(scripted.calls[2], " ")
	if !strings.Contains(slow, "-run "+slowTests) || !strings.Contains(slow, "./own") || !strings.Contains(slow, "./other") {
		t.Fatalf("last stage = %s, want the slow tests of every impacted package", slow)
	}
}

func TestStagedVerdictCountsAKillByADependent(t *testing.T) {
	scripted := &scriptedGo{results: []goResult{{0, passedTests}, {1, failedTest}}}

	got := scripted.mutantRun().stagedVerdict(context.Background(), []string{"test"}, []string{"./own", "./other"})

	if got != mutation.Killed || len(scripted.calls) != 2 {
		t.Fatalf("verdict %s after %d runs", got, len(scripted.calls))
	}
}

func TestStagedVerdictStopsAtAnInfrastructureFailure(t *testing.T) {
	scripted := &scriptedGo{results: []goResult{{1, brokenServer}}}

	got := scripted.mutantRun().stagedVerdict(context.Background(), []string{"test"}, []string{"./own", "./other"})

	if got != mutation.Infrastructure || len(scripted.calls) != maxAttempts {
		t.Fatalf("verdict %s after %d runs", got, len(scripted.calls))
	}
}
