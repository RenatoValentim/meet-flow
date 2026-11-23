// Command quality-gates holds the checks behind scripts/gates that are too intricate for a shell.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
)

const (
	commandChangedPackages = "changed-packages"
	commandSuiteLevel      = "suite-level"
	commandSuiteFailures   = "suite-failures"
	commandCatalogVerify   = "catalog-verify"
	commandMutate          = "mutate"

	exitOK      = 0
	exitFailure = 1
	exitUsage   = 2

	catalogPath = ".github/critical-mutations.tsv"
	usage       = "usage: quality-gates changed-packages <--staged|base> | suite-level <level> <report> | " +
		"suite-failures <report> | catalog-verify | mutate <routine <base>|full> | " +
		"mutation-incident <report <sha>|resolve <sha>|assert-clear>"
)

var errUsage = errors.New(usage)

type invocation struct {
	args   []string
	root   string
	stdout io.Writer
	stderr io.Writer
	getenv func(string) string
}

func main() {
	if filepath.Base(os.Args[0]) == shimProgram {
		os.Exit(runShim(context.Background(), os.Args[1:], os.Getenv, syscall.Exec))
	}
	os.Exit(run(context.Background(), invocation{
		args: os.Args[1:], root: ".", stdout: os.Stdout, stderr: os.Stderr, getenv: os.Getenv,
	}))
}

func run(ctx context.Context, inv invocation) int {
	err := dispatch(ctx, inv)
	if err == nil {
		return exitOK
	}
	_, _ = fmt.Fprintln(inv.stderr, err)
	if errors.Is(err, errUsage) {
		return exitUsage
	}
	return exitFailure
}

func dispatch(ctx context.Context, inv invocation) error {
	if len(inv.args) == 0 {
		return errUsage
	}
	switch inv.args[0] {
	case commandChangedPackages:
		return changedPackages(ctx, inv)
	case commandSuiteLevel:
		return suiteLevel(inv)
	case commandSuiteFailures:
		return suiteFailures(inv)
	case commandCatalogVerify:
		return catalogVerify(inv)
	case commandMutate:
		return mutate(ctx, inv)
	case commandMutationIncident:
		return mutationIncident(ctx, inv)
	}
	return errUsage
}
