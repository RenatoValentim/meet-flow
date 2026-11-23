package suitereport_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/suitereport"
)

func event(action, test string) string {
	if test == "" {
		return `{"Action":"` + action + `","Package":"example/a"}`
	}
	return `{"Action":"` + action + `","Package":"example/a","Test":"` + test + `"}`
}

func evaluate(t *testing.T, level suitereport.Level, events ...string) suitereport.Result {
	t.Helper()
	result, err := suitereport.Evaluate(strings.NewReader(strings.Join(events, "\n")), level)
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	return result
}

func TestEvaluatePassesALevelWhoseTestsPassed(t *testing.T) {
	result := evaluate(t, suitereport.Functional, event("pass", "TestFunctionalLogin"))

	if !result.Passed() {
		t.Fatalf("result = %+v, want passed", result)
	}
}

func TestEvaluateFailsALevelWithoutTests(t *testing.T) {
	result := evaluate(t, suitereport.Acceptance, event("pass", "TestFunctionalLogin"))

	if result.Passed() {
		t.Fatalf("result = %+v, want failed because the level has no tests", result)
	}
}

func TestEvaluateFailsALevelWithAFailedTest(t *testing.T) {
	result := evaluate(t, suitereport.Component,
		event("pass", "TestComponentA"), event("fail", "TestComponentB"))

	if result.Passed() || !slices.Equal(result.Failed, []string{"TestComponentB"}) {
		t.Fatalf("result = %+v, want TestComponentB failed", result)
	}
}

func TestEvaluateIgnoresFailuresOfOtherLevels(t *testing.T) {
	result := evaluate(t, suitereport.Integration,
		event("pass", "TestIntegrationA"), event("fail", "TestFunctionalB"))

	if !result.Passed() {
		t.Fatalf("result = %+v, want passed", result)
	}
}

func TestEvaluateCountsASubtestFailureForItsLevel(t *testing.T) {
	result := evaluate(t, suitereport.Functional,
		event("pass", "TestFunctionalA"), event("fail", "TestFunctionalB/case"))

	if result.Passed() {
		t.Fatalf("result = %+v, want failed", result)
	}
}

func TestEvaluateTreatsUnprefixedTestsAsUnitTests(t *testing.T) {
	result := evaluate(t, suitereport.Unit,
		event("pass", "TestParseEmail"), event("fail", "TestFunctionalB"))

	if !result.Passed() || result.Count != 1 {
		t.Fatalf("result = %+v, want one passing unit test", result)
	}
}

func TestEvaluateFailsUnitLevelOnAnUnprefixedFailure(t *testing.T) {
	result := evaluate(t, suitereport.Unit, event("pass", "TestA"), event("fail", "TestParseEmail"))

	if result.Passed() {
		t.Fatalf("result = %+v, want failed", result)
	}
}

func TestEvaluateRegressionFailsOnAnyTestFailure(t *testing.T) {
	result := evaluate(t, suitereport.Regression,
		event("pass", "TestA"), event("fail", "TestFunctionalB"))

	if result.Passed() {
		t.Fatalf("result = %+v, want failed", result)
	}
}

func TestEvaluateRegressionFailsWhenAPackageFailsWithoutATest(t *testing.T) {
	result := evaluate(t, suitereport.Regression, event("pass", "TestA"), event("fail", ""))

	if result.Passed() || !slices.Equal(result.Failed, []string{"example/a"}) {
		t.Fatalf("result = %+v, want the package reported as failed", result)
	}
}

func TestEvaluateRejectsAReportThatIsNotTestOutput(t *testing.T) {
	_, err := suitereport.Evaluate(strings.NewReader("not json"), suitereport.Unit)

	if err == nil {
		t.Fatal("want an error for a malformed report")
	}
}

func TestParseLevelRejectsAnUnknownLevel(t *testing.T) {
	if _, err := suitereport.ParseLevel("nightly"); err == nil {
		t.Fatal("want an error for an unknown level")
	}
}

func TestParseLevelAcceptsEveryLevel(t *testing.T) {
	for _, name := range []string{"unit", "functional", "component", "acceptance", "integration", "regression"} {
		level, err := suitereport.ParseLevel(name)
		if err != nil || string(level) != name {
			t.Fatalf("ParseLevel(%q) = %q, %v", name, level, err)
		}
	}
}
