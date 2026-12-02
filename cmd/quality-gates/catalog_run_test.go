package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/mutation"
)

func catalogFixture(t *testing.T) (string, []mutation.Mutant) {
	t.Helper()
	root := t.TempDir()
	writeFile(t, root, storeFile, "const q = `SELECT 1 WHERE a = $1`\nconst r = `SELECT 2 WHERE b = $1`\n")
	return root, []mutation.Mutant{
		{ID: "first", File: storeFile, Original: "a = $1", Mutated: "true"},
		{ID: "second", File: storeFile, Original: "b = $1", Mutated: "false"},
	}
}

func runCatalog(t *testing.T, root string, mutants []mutation.Mutant, runGo goRunner) (string, error) {
	t.Helper()
	var stdout bytes.Buffer
	runner := catalogRunner{
		root: root, workDirectory: t.TempDir(), stdout: &stdout,
		mutants: mutantRun{runGo: runGo, reset: func(context.Context) error { return nil }},
	}
	err := runner.run(context.Background(), mutants)
	return stdout.String(), err
}

func TestCatalogRunPassesWhenEveryMutantIsKilled(t *testing.T) {
	root, mutants := catalogFixture(t)

	output, err := runCatalog(t, root, mutants, func(context.Context, []string) (int, string) {
		return 1, failedTest
	})

	if err != nil || !strings.Contains(output, "2 of 2 critical mutations killed") {
		t.Fatalf("error %v, output %q", err, output)
	}
}

func TestCatalogRunFailsAndNamesASurvivor(t *testing.T) {
	root, mutants := catalogFixture(t)

	_, err := runCatalog(t, root, mutants, func(_ context.Context, arguments []string) (int, string) {
		if overlayMentions(t, arguments, "true") {
			return 1, failedTest
		}
		return 0, passedTests
	})

	if err == nil || !strings.Contains(err.Error(), "second") || strings.Contains(err.Error(), "first") {
		t.Fatalf("error = %v, want only the survivor named", err)
	}
}

func TestCatalogRunNeverCountsAnInfrastructureFailureAsAKill(t *testing.T) {
	root, mutants := catalogFixture(t)

	output, err := runCatalog(t, root, mutants, func(context.Context, []string) (int, string) {
		return 1, brokenServer
	})

	if err == nil || !strings.Contains(err.Error(), "infrastructure") {
		t.Fatalf("error = %v", err)
	}
	if !strings.Contains(output, "0 of 2 critical mutations killed") {
		t.Fatalf("output = %q", output)
	}
}

func TestCatalogRunTreatsANotViableMutantAsAFailure(t *testing.T) {
	root, mutants := catalogFixture(t)

	_, err := runCatalog(t, root, mutants, func(context.Context, []string) (int, string) {
		return 1, brokenBuild
	})

	if err == nil || !strings.Contains(err.Error(), "not-viable") {
		t.Fatalf("error = %v", err)
	}
}

func TestCatalogRunFailsOnAMutantWhoseTextIsGone(t *testing.T) {
	root, _ := catalogFixture(t)
	stale := []mutation.Mutant{{ID: "stale", File: storeFile, Original: "gone", Mutated: "x"}}

	_, err := runCatalog(t, root, stale, func(context.Context, []string) (int, string) {
		t.Fatal("no test may run for a stale mutant")
		return 0, ""
	})

	if err == nil || !strings.Contains(err.Error(), "stale") {
		t.Fatalf("error = %v", err)
	}
}

func TestCatalogRunReplacesOnlyTheMutatedFileThroughAnOverlay(t *testing.T) {
	root, mutants := catalogFixture(t)
	original, err := os.ReadFile(filepath.Join(root, storeFile))
	if err != nil {
		t.Fatalf("read source: %v", err)
	}
	var arguments []string

	_, err = runCatalog(t, root, mutants[:1], func(_ context.Context, received []string) (int, string) {
		arguments = received
		if !overlayMentions(t, received, "WHERE true") {
			t.Error("the overlay does not hold the mutated source")
		}
		return 1, failedTest
	})
	if err != nil {
		t.Fatalf("run: %v", err)
	}

	if !slices.Contains(arguments, everyPackage) || !slices.Contains(arguments, failFastFlag) {
		t.Fatalf("arguments = %v, want the whole suite with fail-fast", arguments)
	}
	after, err := os.ReadFile(filepath.Join(root, storeFile))
	if err != nil || !bytes.Equal(original, after) {
		t.Fatalf("the working tree changed: %v", err)
	}
}

func TestCatalogRunTestsOnlyThePackagesThatCanObserveTheMutant(t *testing.T) {
	root, mutants := catalogFixture(t)
	var stdout bytes.Buffer
	var arguments []string
	runner := catalogRunner{
		root: root, workDirectory: t.TempDir(), stdout: &stdout,
		impact: testImpact{"internal/postgres": {"./internal/postgres"}},
		mutants: mutantRun{
			runGo: func(_ context.Context, received []string) (int, string) {
				arguments = received
				return 1, failedTest
			},
			reset: func(context.Context) error { return nil },
		},
	}

	if err := runner.run(context.Background(), mutants[:1]); err != nil {
		t.Fatalf("run: %v", err)
	}

	if !slices.Contains(arguments, "./internal/postgres") || slices.Contains(arguments, everyPackage) {
		t.Fatalf("arguments = %v, want only the impacted package", arguments)
	}
}

func overlayMentions(t *testing.T, arguments []string, text string) bool {
	t.Helper()
	index := slices.Index(arguments, overlayFlag)
	if index < 0 {
		t.Fatalf("arguments %v have no overlay", arguments)
	}
	content, err := os.ReadFile(arguments[index+1])
	if err != nil {
		t.Fatalf("read overlay: %v", err)
	}
	var overlay struct{ Replace map[string]string }
	if err := json.Unmarshal(content, &overlay); err != nil {
		t.Fatalf("parse overlay: %v", err)
	}
	for _, replacement := range overlay.Replace {
		mutated, err := os.ReadFile(replacement)
		if err != nil {
			t.Fatalf("read replacement: %v", err)
		}
		if strings.Contains(string(mutated), text) {
			return true
		}
	}
	return false
}
