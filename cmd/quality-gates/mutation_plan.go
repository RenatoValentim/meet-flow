package main

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/RenatoValentim/meet-flow/internal/mutation"
)

const (
	integrationFlag = "--integration"
	unleashCommand  = "unleash"
)

type verdictTally struct {
	killed         int
	survived       int
	notViable      int
	infrastructure int
}

func excludedPackages() []string {
	return []string{
		"cmd/", "internal/changedpackages", "internal/gorules", "internal/logging",
		"internal/mutation", "internal/pgtest", "internal/postgres", "internal/suitereport",
	}
}

func mutationTargets(selected []string) []string {
	return slices.DeleteFunc(slices.Clone(selected), func(pattern string) bool {
		return slices.ContainsFunc(excludedPackages(), func(excluded string) bool {
			return strings.HasPrefix(strings.TrimPrefix(pattern, "./"), excluded)
		})
	})
}

func gremlinsArguments(target, report string, excludedFiles []string) []string {
	arguments := []string{
		unleashCommand, target, "--workers", "1", "--timeout-coefficient", "15", "-o", report,
		"--invert-assignments", "--invert-bitwise", "--invert-bwassign", "--invert-logical",
		"--invert-loopctrl", "--remove-self-assignments",
	}
	for _, excluded := range excludedPackages() {
		arguments = append(arguments, "-E", excluded)
	}
	for _, file := range excludedFiles {
		arguments = append(arguments, "-E", exactFile(file))
	}
	return append(arguments, integrationFlag, "--coverpkg", everyPackage)
}

func exactFile(name string) string {
	return "^" + regexp.QuoteMeta(name) + "$"
}

func tallyVerdicts(recorded string) verdictTally {
	var tally verdictTally
	for line := range strings.Lines(recorded) {
		switch mutation.Verdict(strings.TrimSpace(line)) {
		case mutation.Killed:
			tally.killed++
		case mutation.Survived:
			tally.survived++
		case mutation.NotViable:
			tally.notViable++
		case mutation.Infrastructure:
			tally.infrastructure++
		}
	}
	return tally
}

func (v verdictTally) check() error {
	if v.infrastructure > 0 {
		return fmt.Errorf("%d mutants are inconclusive because of infrastructure failures", v.infrastructure)
	}
	return nil
}

func (v verdictTally) summary(mode, runtime string) string {
	return fmt.Sprintf("mutation %s: runtime %s, killed %d, survived %d, not viable %d, %s %d",
		mode, runtime, v.killed, v.survived, v.notViable, mutation.Infrastructure, v.infrastructure)
}
