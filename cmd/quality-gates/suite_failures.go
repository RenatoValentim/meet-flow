package main

import (
	"fmt"
	"os"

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
