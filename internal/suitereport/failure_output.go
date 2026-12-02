// Package suitereport explains why a recorded test run failed.
package suitereport

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

const (
	actionFail        = "fail"
	actionOutput      = "output"
	actionBuildOutput = "build-output"
	subtestSplit      = "/"
)

type outputEvent struct {
	Action  string
	Package string
	Test    string
	Output  string
}

// FailureOutput returns what each failed test or package printed, so a person can see why a
// recorded run failed. It returns an error when the report is not valid test output.
func FailureOutput(report io.Reader) (string, error) {
	var failures, build strings.Builder
	printed := make(map[string]*strings.Builder)
	decoder := json.NewDecoder(report)
	for {
		var event outputEvent
		err := decoder.Decode(&event)
		if errors.Is(err, io.EOF) {
			return build.String() + failures.String(), nil
		}
		if err != nil {
			return "", fmt.Errorf("read test report: %w", err)
		}
		key := event.Package + subtestSplit + event.Test
		switch event.Action {
		case actionBuildOutput:
			build.WriteString(event.Output)
		case actionOutput:
			if printed[key] == nil {
				printed[key] = &strings.Builder{}
			}
			printed[key].WriteString(event.Output)
		case actionFail:
			if buffer := printed[key]; buffer != nil {
				fmt.Fprintf(&failures, "--- %s %s\n%s", event.Package, event.Test, buffer)
			}
		}
	}
}
