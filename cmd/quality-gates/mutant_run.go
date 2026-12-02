package main

import (
	"context"
	"slices"

	"github.com/RenatoValentim/meet-flow/internal/mutation"
)

const (
	maxAttempts = 3

	goTestCommand  = "test"
	failFastFlag   = "-failfast"
	skipFlag       = "-skip"
	runFlag        = "-run"
	everyPackage   = "./..."
	slowTests      = "^TestFunctionalSlow"
	lifecycleTests = "^TestIntegrationLifecycle"
	fastTestsSkip  = slowTests + "|" + lifecycleTests

	shimSurvived       = 0
	shimKilled         = 1
	shimNotViable      = 2
	shimInfrastructure = 3
)

type goRunner func(ctx context.Context, arguments []string) (int, string)

type mutantRun struct {
	runGo goRunner
	reset func(context.Context) error
}

func (m mutantRun) verdict(ctx context.Context, arguments []string) mutation.Verdict {
	verdict := m.attempt(ctx, withFlag(arguments, skipFlag, fastTestsSkip))
	if verdict == mutation.Survived && slices.Contains(arguments, everyPackage) {
		return m.attempt(ctx, withFlag(arguments, runFlag, slowTests))
	}
	return verdict
}

func (m mutantRun) attempt(ctx context.Context, arguments []string) mutation.Verdict {
	verdict := mutation.Infrastructure
	for range maxAttempts {
		exitCode, output := m.runGo(ctx, arguments)
		verdict = mutation.Classify(exitCode, output)
		if err := m.reset(ctx); err != nil {
			return mutation.Infrastructure
		}
		if verdict != mutation.Infrastructure {
			return verdict
		}
	}
	return verdict
}

func withFlag(arguments []string, flag, value string) []string {
	return slices.Insert(slices.Clone(arguments), 1, flag, value)
}

func shimExitCode(verdict mutation.Verdict) int {
	switch verdict {
	case mutation.Survived:
		return shimSurvived
	case mutation.Killed:
		return shimKilled
	case mutation.NotViable:
		return shimNotViable
	}
	return shimInfrastructure
}

func isMutantRun(arguments []string) bool {
	return len(arguments) > 0 && arguments[0] == goTestCommand && slices.Contains(arguments, failFastFlag)
}

func fastTestCommand(arguments []string) []string {
	if len(arguments) == 0 || arguments[0] != goTestCommand {
		return arguments
	}
	return slices.Insert(withFlag(arguments, skipFlag, fastTestsSkip), 1, noCacheFlag)
}
