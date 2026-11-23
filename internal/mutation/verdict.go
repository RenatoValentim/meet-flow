package mutation

import (
	"regexp"
	"strings"
)

// Verdict is the outcome of running the tests against one mutant.
type Verdict string

// The possible verdicts of a mutant.
const (
	Killed         Verdict = "killed"
	Survived       Verdict = "survived"
	NotViable      Verdict = "not-viable"
	Infrastructure Verdict = "infrastructure"
)

const (
	infrastructureMarkers = `pgtest: |connect as admin|too many clients`
	buildFailureMarkers   = `[build failed]`
	setupFailureMarkers   = `[setup failed]`
	testFailureMarkers    = `(?m)^(--- FAIL:|panic:)`
)

// Classify separates real kills from build and infrastructure failures, given the exit code and
// combined output of a test run. A failure with no failing test is an infrastructure failure, so
// that it is never counted as a kill.
func Classify(exitCode int, output string) Verdict {
	switch {
	case regexp.MustCompile(infrastructureMarkers).MatchString(output):
		return Infrastructure
	case strings.Contains(output, buildFailureMarkers), strings.Contains(output, setupFailureMarkers):
		return NotViable
	case exitCode == 0:
		return Survived
	case regexp.MustCompile(testFailureMarkers).MatchString(output):
		return Killed
	}
	return Infrastructure
}
