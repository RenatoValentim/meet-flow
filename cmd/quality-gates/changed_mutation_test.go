package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/mutation"
)

func commitChange(t *testing.T, root, name, content string) {
	t.Helper()
	writeFile(t, root, name, content)
	git(t, root, "add", ".")
	git(t, root, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "--quiet", "-m", "change")
}

func changedPlan(t *testing.T, root string) mutationPlan {
	t.Helper()
	plan, err := planMutation(context.Background(), invocation{
		args: []string{"mutate", "changed", "base"}, root: root, getenv: environment(nil),
	})
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	return plan
}

func TestChangedPlanMutatesOnlyPackagesChangedSinceTheBase(t *testing.T) {
	root := repository(t)
	git(t, root, "tag", "base")
	commitChange(t, root, "internal/beta/beta.go", "package beta\n\nconst B = 1\n")

	if got := changedPlan(t, root).targets; !slices.Equal(got, []string{"./internal/beta"}) {
		t.Fatalf("targets = %v", got)
	}
}

func catalogOfBothPackages() []mutation.Mutant {
	return []mutation.Mutant{{ID: "a", File: "internal/alpha/alpha.go"}, {ID: "b", File: "internal/beta/beta.go"}}
}

func TestChangedPlanRunsEveryCatalogMutantAndNoOtherWhenABuildInputChanged(t *testing.T) {
	root := repository(t)
	git(t, root, "tag", "base")
	commitChange(t, root, "go.mod", "module example\n\ngo 1.24\n")

	plan := changedPlan(t, root)

	if mutants := plan.catalogMutants(root, catalogOfBothPackages()); len(plan.targets) != 0 || len(mutants) != 2 {
		t.Fatalf("targets %v, catalog mutants %+v", plan.targets, mutants)
	}
}

func TestChangedPlanMutatesNothingWhenOnlyTestsChanged(t *testing.T) {
	root := repository(t)
	git(t, root, "tag", "base")
	commitChange(t, root, "internal/beta/beta_test.go", "package beta\n\nconst helper = 1\n")

	plan := changedPlan(t, root)

	if mutants := plan.catalogMutants(root, catalogOfBothPackages()); len(plan.targets) != 0 || len(mutants) != 0 {
		t.Fatalf("targets %v, catalog mutants %+v", plan.targets, mutants)
	}
}

func TestChangedPlanKeepsTheCatalogWhenProductionLinesWereOnlyRemoved(t *testing.T) {
	root := repository(t)
	commitChange(t, root, "internal/beta/beta.go", "package beta\n\nconst B = 1\n")
	git(t, root, "tag", "base")
	commitChange(t, root, "internal/beta/beta.go", "package beta\n")

	plan := changedPlan(t, root)

	mutants := plan.catalogMutants(root, catalogOfBothPackages())
	if len(plan.targets) != 0 || len(mutants) != 1 || mutants[0].ID != "b" {
		t.Fatalf("targets %v, catalog mutants %+v", plan.targets, mutants)
	}
}

func TestChangedPlanDividesOnlyTheChangedFilesAmongShards(t *testing.T) {
	root := repository(t)
	git(t, root, "tag", "base")
	commitChange(t, root, "internal/beta/one.go", "package beta\n\nconst One = 1\n")
	commitChange(t, root, "internal/beta/two.go", "package beta\n\nconst Two = 2\n")
	want := map[string][]string{"1/2": {"two.go"}, "2/2": {"one.go"}}

	for current, excluded := range want {
		plan, err := planMutation(context.Background(), invocation{
			args: []string{"mutate", "changed", "base"}, root: root,
			getenv: environment(map[string]string{shardVariable: current}),
		})
		if err != nil {
			t.Fatalf("plan %s: %v", current, err)
		}
		if !slices.Equal(plan.targets, []string{"./internal/beta"}) || !slices.Equal(plan.excludedFiles["./internal/beta"], excluded) {
			t.Errorf("shard %s: targets %v, excluded %v, want %v excluded", current, plan.targets, plan.excludedFiles, excluded)
		}
	}
}

func TestChangedRunComparesLinesFromInsideThePackageWithoutContext(t *testing.T) {
	root := repository(t)
	git(t, root, "tag", "base")
	commitChange(t, root, "internal/beta/beta.go", "package beta\n\nconst B = 1\n")
	gremlins := writeExecutable(t, t.TempDir(), "gremlins",
		`echo "in $(pwd -P) with $* relative=$(git config diff.relative) context=$(git config diff.context)"`)
	var output bytes.Buffer
	t.Chdir(root)
	inv := invocation{
		root: ".", stdout: &output, stderr: &output,
		getenv: environment(map[string]string{gremlinsVariable: gremlins, pathVariable: os.Getenv(pathVariable)}),
	}

	if _, err := runGremlins(context.Background(), inv, changedPlan(t, root), t.TempDir(), "go"); err != nil {
		t.Fatalf("run: %v", err)
	}

	directory, err := filepath.EvalSymlinks(filepath.Join(root, "internal/beta"))
	if err != nil {
		t.Fatalf("resolve package: %v", err)
	}
	for _, want := range []string{"in " + directory + " with", "unleash " + directory, "--diff base", "relative=true", "context=0"} {
		if !strings.Contains(output.String(), want) {
			t.Errorf("run %q does not contain %q", output.String(), want)
		}
	}
}

func TestChangedPlanKeepsOnlyCatalogMutantsOfChangedPackages(t *testing.T) {
	root := repository(t)
	git(t, root, "tag", "base")
	commitChange(t, root, "internal/beta/beta.go", "package beta\n\nconst B = 1\n")

	got := changedPlan(t, root).catalogMutants(root, catalogOfBothPackages())

	if len(got) != 1 || got[0].ID != "b" {
		t.Fatalf("catalog mutants = %+v", got)
	}
}

func TestChangedPlanNeedsABase(t *testing.T) {
	code, _, stderr := invoke(t, repository(t), "mutate", "changed")

	if code != exitUsage || !strings.Contains(stderr, "usage:") {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
}

func TestFullPlanLeavesPostgresToTheCriticalCatalog(t *testing.T) {
	root := repository(t)
	commitChange(t, root, "internal/postgres/store.go", "package postgres\n")
	plan, err := planMutation(context.Background(), invocation{
		args: []string{"mutate", "full"}, root: root, getenv: environment(nil),
	})
	if err != nil {
		t.Fatalf("plan: %v", err)
	}

	mutants := plan.catalogMutants(root, []mutation.Mutant{{ID: "isolation", File: "internal/postgres/store.go"}})

	if slices.Contains(plan.targets, "./internal/postgres") || len(mutants) != 1 {
		t.Fatalf("targets %v, catalog mutants %+v", plan.targets, mutants)
	}
}

func TestChangedPlanIgnoresLintConfiguration(t *testing.T) {
	root := repository(t)
	git(t, root, "tag", "base")
	commitChange(t, root, ".golangci.yml", "version: \"2\"\n")
	commitChange(t, root, "internal/gorules/rules.go", "package gorules\n")

	if got := changedPlan(t, root).targets; len(got) != 0 {
		t.Fatalf("targets = %v, want none", got)
	}
}
