package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/RenatoValentim/meet-flow/internal/mutation"
	"github.com/RenatoValentim/meet-flow/internal/pgtest"
)

const (
	realGoVariable   = "QUALITY_GATES_REAL_GO"
	verdictsVariable = "QUALITY_GATES_VERDICTS"
	shimProgram      = "go"
)

type processReplacer func(binary string, arguments, environment []string) error

func runShim(ctx context.Context, arguments []string, getenv func(string) string, replace processReplacer) int {
	binary := getenv(realGoVariable)
	if !isMutantRun(arguments) {
		err := replace(binary, append([]string{shimProgram}, fastTestCommand(arguments)...), os.Environ())
		_, _ = fmt.Fprintln(os.Stderr, "go shim:", err)
		return shimInfrastructure
	}
	dsn := getenv(pgtest.ServerVariable)
	verdict := mutantRun{runGo: realGoRunner(binary, ""), reset: resetDatabases(dsn)}.verdict(ctx, arguments)
	if err := recordVerdict(getenv(verdictsVariable), verdict); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "go shim:", err)
		return shimInfrastructure
	}
	return shimExitCode(verdict)
}

func realGoBinary(ctx context.Context) (string, error) {
	output, err := exec.CommandContext(ctx, shimProgram, "env", "GOROOT").Output()
	if err != nil {
		return "", fmt.Errorf("find go: %w", err)
	}
	return filepath.Join(strings.TrimSpace(string(output)), "bin", shimProgram), nil
}

func realGoRunner(binary, directory string) goRunner {
	return func(ctx context.Context, arguments []string) (int, string) {
		command := exec.CommandContext(ctx, binary, arguments...)
		command.Dir = directory
		output, err := command.CombinedOutput()
		if err == nil {
			return 0, string(output)
		}
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return exit.ExitCode(), string(output)
		}
		return shimInfrastructure, string(output) + err.Error()
	}
}

func resetDatabases(dsn string) func(context.Context) error {
	return func(ctx context.Context) error {
		return pgtest.DropTestDatabases(ctx, dsn)
	}
}

func recordVerdict(path string, verdict mutation.Verdict) error {
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("open verdicts: %w", err)
	}
	defer func() { _ = file.Close() }()
	if _, err := fmt.Fprintln(file, verdict); err != nil {
		return fmt.Errorf("record verdict: %w", err)
	}
	return nil
}
