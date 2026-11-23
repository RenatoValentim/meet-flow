package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/RenatoValentim/meet-flow/internal/suitereport"
)

func suiteFailures(inv invocation) error {
	if len(inv.args) != 2 {
		return errUsage
	}
	report, err := os.Open(inv.args[1])
	if err != nil {
		return fmt.Errorf("open test report: %w", err)
	}
	defer func() { _ = report.Close() }()

	output, err := suitereport.FailureOutput(report)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprint(inv.stdout, output); err != nil {
		return fmt.Errorf("write failures: %w", err)
	}
	return nil
}

func suiteLevel(inv invocation) error {
	if len(inv.args) != 3 {
		return errUsage
	}
	level, err := suitereport.ParseLevel(inv.args[1])
	if err != nil {
		return err
	}
	report, err := os.Open(inv.args[2])
	if err != nil {
		return fmt.Errorf("open test report: %w", err)
	}
	defer func() { _ = report.Close() }()

	result, err := suitereport.Evaluate(report, level)
	if err != nil {
		return err
	}
	if len(result.Failed) > 0 {
		return fmt.Errorf("%s: failed: %s", level, strings.Join(result.Failed, ", "))
	}
	if !result.Passed() {
		return fmt.Errorf("no %s tests found", level)
	}
	if _, err := fmt.Fprintf(inv.stdout, "%s: %d passed\n", level, result.Count); err != nil {
		return fmt.Errorf("write result: %w", err)
	}
	return nil
}
