// Package suitereport decides whether a test level passed from one recorded test run.
package suitereport

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

// Level is a test level selected by test name prefix.
type Level string

// The levels a single recorded test run can answer for.
const (
	Unit        Level = "unit"
	Functional  Level = "functional"
	Component   Level = "component"
	Acceptance  Level = "acceptance"
	Integration Level = "integration"
	Regression  Level = "regression"
)

const (
	actionPass      = "pass"
	actionFail      = "fail"
	subtestSplit    = "/"
	functionalNames = "TestFunctional"
	componentNames  = "TestComponent"
	acceptanceNames = "TestAcceptance"
	integrationName = "TestIntegration"
)

// Result is the outcome of one level in a recorded test run.
type Result struct {
	Count  int
	Failed []string
}

// Passed reports whether the level ran at least one test and none failed.
func (r Result) Passed() bool {
	return r.Count > 0 && len(r.Failed) == 0
}

type testEvent struct {
	Action  string
	Package string
	Test    string
}

// ParseLevel converts a level name to its Level, or returns an error for an unknown name.
func ParseLevel(raw string) (Level, error) {
	switch level := Level(raw); level {
	case Unit, Functional, Component, Acceptance, Integration, Regression:
		return level, nil
	}
	return "", fmt.Errorf("unknown test level %q", raw)
}

// Evaluate reads `go test -json` events and returns the outcome of level. Regression covers every
// test and also fails on a package that failed without a test, such as a build failure. It returns
// an error when the report is not valid test output.
func Evaluate(report io.Reader, level Level) (Result, error) {
	var result Result
	decoder := json.NewDecoder(report)
	for {
		var event testEvent
		err := decoder.Decode(&event)
		if errors.Is(err, io.EOF) {
			return result, nil
		}
		if err != nil {
			return Result{}, fmt.Errorf("read test report: %w", err)
		}
		result.record(event, level)
	}
}

func (r *Result) record(event testEvent, level Level) {
	if event.Test == "" {
		if event.Action == actionFail && level == Regression {
			r.Failed = append(r.Failed, event.Package)
		}
		return
	}
	if level != Regression && levelOf(event.Test) != level {
		return
	}
	switch event.Action {
	case actionFail:
		r.Failed = append(r.Failed, event.Test)
	case actionPass:
		if !strings.Contains(event.Test, subtestSplit) {
			r.Count++
		}
	}
}

func levelOf(test string) Level {
	switch {
	case strings.HasPrefix(test, functionalNames):
		return Functional
	case strings.HasPrefix(test, componentNames):
		return Component
	case strings.HasPrefix(test, acceptanceNames):
		return Acceptance
	case strings.HasPrefix(test, integrationName):
		return Integration
	}
	return Unit
}
