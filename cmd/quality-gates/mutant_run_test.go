package main

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/mutation"
)

const (
	failedTest   = "--- FAIL: TestA (0.00s)\nFAIL\n"
	passedTests  = "ok  \texample/a\t0.1s\n"
	brokenBuild  = "FAIL\texample/a [build failed]\n"
	brokenServer = "pgtest: start postgres container: refused\nFAIL\n"
)

type goResult struct {
	exit   int
	output string
}

type scriptedGo struct {
	results []goResult
	calls   [][]string
	resets  int
}

func (s *scriptedGo) run(_ context.Context, arguments []string) (int, string) {
	s.calls = append(s.calls, arguments)
	result := s.results[min(len(s.calls)-1, len(s.results)-1)]
	return result.exit, result.output
}

func (s *scriptedGo) reset(context.Context) error {
	s.resets++
	return nil
}

func (s *scriptedGo) mutantRun() mutantRun {
	return mutantRun{runGo: s.run, reset: s.reset}
}

func wholeSuite() []string {
	return []string{"test", "-failfast", "./..."}
}

func TestMutantVerdictStopsAtAFastKill(t *testing.T) {
	scripted := &scriptedGo{results: []goResult{{1, failedTest}}}

	got := scripted.mutantRun().verdict(context.Background(), wholeSuite())

	if got != mutation.Killed || len(scripted.calls) != 1 {
		t.Fatalf("verdict %s after %d runs, want killed after one", got, len(scripted.calls))
	}
}

func TestMutantVerdictLeavesSlowTestsOutOfTheFirstRun(t *testing.T) {
	scripted := &scriptedGo{results: []goResult{{1, failedTest}}}

	scripted.mutantRun().verdict(context.Background(), wholeSuite())

	if !slices.Contains(scripted.calls[0], "-skip") ||
		!strings.Contains(strings.Join(scripted.calls[0], " "), "TestFunctionalSlow") {
		t.Fatalf("first run = %v, want the slow tests skipped", scripted.calls[0])
	}
}

func TestMutantVerdictRunsSlowTestsBeforeDeclaringSurvival(t *testing.T) {
	scripted := &scriptedGo{results: []goResult{{0, passedTests}, {0, passedTests}}}

	got := scripted.mutantRun().verdict(context.Background(), wholeSuite())

	if got != mutation.Survived || len(scripted.calls) != 2 {
		t.Fatalf("verdict %s after %d runs, want survived after two", got, len(scripted.calls))
	}
	if !strings.Contains(strings.Join(scripted.calls[1], " "), "-run ^TestFunctionalSlow") {
		t.Fatalf("second run = %v, want only the slow tests", scripted.calls[1])
	}
}

func TestMutantVerdictCountsAKillBySlowTests(t *testing.T) {
	scripted := &scriptedGo{results: []goResult{{0, passedTests}, {1, failedTest}}}

	if got := scripted.mutantRun().verdict(context.Background(), wholeSuite()); got != mutation.Killed {
		t.Fatalf("verdict = %s, want killed", got)
	}
}

func TestMutantVerdictRunsNoSlowTestsForASinglePackage(t *testing.T) {
	scripted := &scriptedGo{results: []goResult{{0, passedTests}}}

	got := scripted.mutantRun().verdict(context.Background(), []string{"test", "-failfast", "./internal/totp"})

	if got != mutation.Survived || len(scripted.calls) != 1 {
		t.Fatalf("verdict %s after %d runs, want survived after one", got, len(scripted.calls))
	}
}

func TestMutantVerdictRetriesAnInfrastructureFailure(t *testing.T) {
	scripted := &scriptedGo{results: []goResult{{1, brokenServer}, {1, failedTest}}}

	got := scripted.mutantRun().verdict(context.Background(), wholeSuite())

	if got != mutation.Killed || len(scripted.calls) != 2 || scripted.resets == 0 {
		t.Fatalf("verdict %s, %d runs, %d resets", got, len(scripted.calls), scripted.resets)
	}
}

func TestMutantVerdictNeverCountsARepeatedInfrastructureFailureAsAKill(t *testing.T) {
	scripted := &scriptedGo{results: []goResult{{1, brokenServer}}}

	got := scripted.mutantRun().verdict(context.Background(), wholeSuite())

	if got != mutation.Infrastructure || len(scripted.calls) != maxAttempts {
		t.Fatalf("verdict %s after %d runs, want infrastructure after %d", got, len(scripted.calls), maxAttempts)
	}
}

func TestMutantVerdictReportsABuildFailureAsNotViable(t *testing.T) {
	scripted := &scriptedGo{results: []goResult{{1, brokenBuild}}}

	if got := scripted.mutantRun().verdict(context.Background(), wholeSuite()); got != mutation.NotViable {
		t.Fatalf("verdict = %s, want not viable", got)
	}
}

func TestMutantVerdictClearsDatabasesAfterEachRun(t *testing.T) {
	scripted := &scriptedGo{results: []goResult{{1, failedTest}}}

	scripted.mutantRun().verdict(context.Background(), wholeSuite())

	if scripted.resets != 1 {
		t.Fatalf("resets = %d, want 1", scripted.resets)
	}
}

func TestShimExitCodeTellsGremlinsTheVerdict(t *testing.T) {
	cases := map[mutation.Verdict]int{
		mutation.Survived: 0, mutation.Killed: 1, mutation.NotViable: 2, mutation.Infrastructure: 3,
	}
	for verdict, want := range cases {
		if got := shimExitCode(verdict); got != want {
			t.Errorf("shimExitCode(%s) = %d, want %d", verdict, got, want)
		}
	}
}

func TestIsMutantRunRecognizesGremlinsMutantCommands(t *testing.T) {
	if !isMutantRun([]string{"test", "-timeout", "5s", "-failfast", "./..."}) {
		t.Error("a failfast test command is a mutant run")
	}
	if isMutantRun([]string{"test", "-cover", "./..."}) || isMutantRun([]string{"list", "-failfast"}) {
		t.Error("coverage and non-test commands are not mutant runs")
	}
}

func TestFastTestCommandMeasuresRealTimeInsteadOfACachedResult(t *testing.T) {
	got := fastTestCommand([]string{"test", "-cover", "./internal/totp/..."})

	if !slices.Contains(got, noCacheFlag) {
		t.Fatalf("test command = %v: a cached coverage run makes mutant timeouts too short", got)
	}
}

func TestFastTestCommandLeavesOtherCommandsAlone(t *testing.T) {
	got := fastTestCommand([]string{"test", "-cover", "./..."})
	if !slices.Contains(got, "-skip") || !strings.Contains(strings.Join(got, " "), "TestIntegrationLifecycle") {
		t.Fatalf("test command = %v, want the lifecycle tests skipped", got)
	}

	other := []string{"list", "./..."}
	if !slices.Equal(fastTestCommand(other), other) {
		t.Fatalf("go list changed: %v", fastTestCommand(other))
	}
}
