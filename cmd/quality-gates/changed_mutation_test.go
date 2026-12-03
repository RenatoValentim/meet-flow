package main

import (
	"context"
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

func TestChangedPlanMutatesEveryPackageWhenABuildInputChanged(t *testing.T) {
	root := repository(t)
	git(t, root, "tag", "base")
	commitChange(t, root, "go.mod", "module example\n\ngo 1.24\n")

	if got := changedPlan(t, root).targets; !slices.Equal(got, []string{"./internal/alpha", "./internal/beta"}) {
		t.Fatalf("targets = %v", got)
	}
}

func TestChangedPlanKeepsOnlyCatalogMutantsOfChangedPackages(t *testing.T) {
	root := repository(t)
	git(t, root, "tag", "base")
	commitChange(t, root, "internal/beta/beta.go", "package beta\n\nconst B = 1\n")
	mutants := []mutation.Mutant{{ID: "a", File: "internal/alpha/alpha.go"}, {ID: "b", File: "internal/beta/beta.go"}}

	got := changedPlan(t, root).catalogMutants(root, mutants)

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
