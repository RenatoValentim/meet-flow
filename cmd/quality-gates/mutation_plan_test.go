package main

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/mutation"
)

func TestRoutineMutationRefusesAnEmptyBase(t *testing.T) {
	code, _, stderr := invoke(t, repository(t), "mutate", "routine", "")

	if code != exitUsage || !strings.Contains(stderr, "usage:") {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
}

func TestRoutineMutationSkipsWhenNoProductPackageChanged(t *testing.T) {
	root := repository(t)
	git(t, root, "checkout", "--quiet", "-b", "ticket")
	writeFile(t, root, "README.md", "changed\n")
	git(t, root, "add", ".")
	git(t, root, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "--quiet", "-m", "docs")

	code, stdout, stderr := invoke(t, root, "mutate", "routine", "main")

	if code != exitOK || !strings.Contains(stdout, "skipping mutation testing") {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

func TestRoutinePlanRunsTheCatalogWhenOnlyAnExcludedPackageChanged(t *testing.T) {
	root := repository(t)
	git(t, root, "checkout", "--quiet", "-b", "ticket")
	writeFile(t, root, "cmd/meet-flow/serve.go", "package main\n")
	git(t, root, "add", ".")
	git(t, root, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "--quiet", "-m", "serve")

	plan, err := planMutation(context.Background(), invocation{args: []string{"mutate", "routine", "main"}, root: root, getenv: environment(nil)})
	if err != nil {
		t.Fatalf("plan: %v", err)
	}

	if !plan.runsCatalog || len(plan.targets) != 0 {
		t.Fatalf("plan = %+v, want the catalog and no automatic targets", plan)
	}
}

func TestRoutinePlanRunsTheCatalogWhenOnlyTheCatalogChanged(t *testing.T) {
	root := repository(t)
	git(t, root, "checkout", "--quiet", "-b", "ticket")
	writeFile(t, root, catalogPath, catalogHeaderLine)
	git(t, root, "add", ".")
	git(t, root, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "--quiet", "-m", "catalog")

	plan, err := planMutation(context.Background(), invocation{args: []string{"mutate", "routine", "main"}, root: root, getenv: environment(nil)})
	if err != nil {
		t.Fatalf("plan: %v", err)
	}

	if !plan.runsCatalog {
		t.Fatalf("plan = %+v, want the catalog to run", plan)
	}
}

func TestMutationTargetsKeepOnlyProductPackages(t *testing.T) {
	got := mutationTargets([]string{
		"./cmd/meet-flow", "./cmd/quality-gates", "./internal/changedpackages", "./internal/gorules",
		"./internal/identity", "./internal/logging", "./internal/mutation", "./internal/pgtest",
		"./internal/postgres", "./internal/suitereport",
	})

	want := []string{"./internal/identity", "./internal/postgres"}
	if !slices.Equal(got, want) {
		t.Fatalf("targets = %v, want %v", got, want)
	}
}

func TestRoutinePlanExpandsASharedBuildInputToEveryProductPackage(t *testing.T) {
	root := repository(t)
	git(t, root, "checkout", "--quiet", "-b", "ticket")
	writeFile(t, root, "go.mod", "module example\n\ngo 1.24\n")
	git(t, root, "add", ".")
	git(t, root, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "--quiet", "-m", "module")

	plan, err := planMutation(context.Background(), invocation{
		args: []string{"mutate", "routine", "main"}, root: root, getenv: environment(nil),
	})
	if err != nil {
		t.Fatalf("plan: %v", err)
	}

	if want := []string{"./internal/alpha", "./internal/beta"}; !slices.Equal(plan.targets, want) {
		t.Fatalf("targets = %v, want %v", plan.targets, want)
	}
}

func TestFullPlanSplitsProductPackagesAcrossShards(t *testing.T) {
	root := repository(t)
	var seen []string
	for _, current := range []string{"1/2", "2/2"} {
		plan, err := planMutation(context.Background(), invocation{
			args: []string{"mutate", "full"}, root: root,
			getenv: environment(map[string]string{shardVariable: current}),
		})
		if err != nil {
			t.Fatalf("plan %s: %v", current, err)
		}
		if len(plan.targets) != 1 || !plan.runsCatalog {
			t.Fatalf("plan %s = %+v, want one package and the catalog", current, plan)
		}
		seen = append(seen, plan.targets...)
	}

	if want := []string{"./internal/alpha", "./internal/beta"}; !slices.Equal(seen, want) {
		t.Fatalf("shards covered %v, want %v", seen, want)
	}
}

func TestPlanRejectsAnInvalidShard(t *testing.T) {
	_, err := planMutation(context.Background(), invocation{
		args: []string{"mutate", "full"}, root: repository(t),
		getenv: environment(map[string]string{shardVariable: "3/2"}),
	})

	if err == nil || !strings.Contains(err.Error(), "shard") {
		t.Fatalf("error = %v", err)
	}
}

func TestCatalogShardsCoverEveryMutantExactlyOnce(t *testing.T) {
	mutants := []mutation.Mutant{{ID: "a"}, {ID: "b"}, {ID: "c"}, {ID: "d"}, {ID: "e"}}
	var seen []string
	for number := 1; number <= 2; number++ {
		for _, mutant := range mutantsInShard(mutants, shard{number: number, total: 2}) {
			seen = append(seen, mutant.ID)
		}
	}
	slices.Sort(seen)

	if want := []string{"a", "b", "c", "d", "e"}; !slices.Equal(seen, want) {
		t.Fatalf("shards covered %v, want %v", seen, want)
	}
}

func TestPackageLevelArgumentsDoNotRunTheWholeSuite(t *testing.T) {
	got := gremlinsArguments("./internal/identity", false, "report.json")

	if slices.Contains(got, integrationFlag) {
		t.Fatalf("arguments = %v, want package-level tests", got)
	}
	if got[0] != "unleash" || got[1] != "./internal/identity" {
		t.Fatalf("arguments = %v, want unleash of the package", got)
	}
}

func TestFullArgumentsRunTheWholeSuiteForEachMutant(t *testing.T) {
	got := gremlinsArguments("./internal/identity", true, "report.json")

	if !slices.Contains(got, integrationFlag) {
		t.Fatalf("arguments = %v, want the complete suite", got)
	}
}

func TestGremlinsArgumentsUseOneWorkerAndNoCPULimit(t *testing.T) {
	got := strings.Join(gremlinsArguments("./internal/identity", true, "report.json"), " ")

	if !strings.Contains(got, "--workers 1") || strings.Contains(got, "--test-cpu") {
		t.Fatalf("arguments = %s", got)
	}
}

func TestTallyCountsEachVerdict(t *testing.T) {
	got := tallyVerdicts("killed\nkilled\nsurvived\nnot-viable\ninfrastructure\n")

	want := verdictTally{killed: 2, survived: 1, notViable: 1, infrastructure: 1}
	if got != want {
		t.Fatalf("tally = %+v, want %+v", got, want)
	}
}

func TestTallyFailsOnlyOnInfrastructure(t *testing.T) {
	if err := (verdictTally{killed: 3, survived: 1, notViable: 1}).check(); err != nil {
		t.Fatalf("check: %v", err)
	}

	err := (verdictTally{killed: 3, infrastructure: 2}).check()

	if err == nil || !strings.Contains(err.Error(), "2") {
		t.Fatalf("error = %v, want the inconclusive mutants counted", err)
	}
}

func TestSummaryReportsRuntimeAndEveryVerdict(t *testing.T) {
	got := verdictTally{killed: 137, survived: 2, notViable: 25, infrastructure: 1}.summary("full", "7m38s")

	for _, want := range []string{"full", "7m38s", "137", "25", string(mutation.Infrastructure)} {
		if !strings.Contains(got, want) {
			t.Errorf("summary %q does not mention %q", got, want)
		}
	}
}
