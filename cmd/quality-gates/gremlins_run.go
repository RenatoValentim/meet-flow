package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

const (
	gremlinsVariable = "GREMLINS"
	gremlinsDefault  = "gremlins"
	pathVariable     = "PATH"
	diffFlag         = "--diff"
)

func runGremlins(
	ctx context.Context, inv invocation, plan mutationPlan, workDirectory, goBinary string,
) (verdictTally, error) {
	shimDirectory, err := linkGoShim(workDirectory)
	if err != nil {
		return verdictTally{}, err
	}
	verdicts := filepath.Join(workDirectory, "verdicts")
	binary := inv.getenv(gremlinsVariable)
	if binary == "" {
		binary = gremlinsDefault
	}
	environment := append(os.Environ(),
		pathVariable+"="+shimDirectory+string(os.PathListSeparator)+inv.getenv(pathVariable),
		realGoVariable+"="+goBinary, verdictsVariable+"="+verdicts)

	root, err := filepath.Abs(inv.root)
	if err != nil {
		return verdictTally{}, fmt.Errorf("resolve repository root: %w", err)
	}
	var failures []error
	for index, target := range plan.targets {
		report := gremlinsReportPath(workDirectory, index)
		command := gremlinsCommand(ctx, root, binary, target, report, plan)
		command.Stdout, command.Stderr, command.Env = inv.stdout, inv.stderr, append(command.Env, environment...)
		if err := command.Run(); err != nil {
			failures = append(failures, fmt.Errorf("gremlins on %s: %w", target, err))
		}
	}
	recorded, err := os.ReadFile(verdicts)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		failures = append(failures, fmt.Errorf("read verdicts: %w", err))
	}
	return tallyVerdicts(string(recorded)), errors.Join(failures...)
}

// gremlinsCommand mutates the target, or only the lines added to it since the base of the plan.
//
// Gremlins names files from the package while Git names them from the repository root, so it would skip
// every line. It also misplaces the second of two nearby changes. Running inside the package with
// relative names and no context lines avoids both.
func gremlinsCommand(ctx context.Context, root, binary, target, report string, plan mutationPlan) *exec.Cmd {
	if plan.base == "" {
		command := exec.CommandContext(ctx, binary, gremlinsArguments(target, report, plan.excludedFiles[target])...)
		command.Dir = root
		return command
	}
	directory := filepath.Join(root, target)
	arguments := append(gremlinsArguments(directory, report, plan.excludedFiles[target]), diffFlag, plan.base)
	command := exec.CommandContext(ctx, binary, arguments...)
	command.Dir = directory
	command.Env = []string{
		"GIT_CONFIG_COUNT=2", "GIT_CONFIG_KEY_0=diff.relative", "GIT_CONFIG_VALUE_0=true",
		"GIT_CONFIG_KEY_1=diff.context", "GIT_CONFIG_VALUE_1=0",
	}
	return command
}

func linkGoShim(workDirectory string) (string, error) {
	shimDirectory := filepath.Join(workDirectory, "shim")
	if err := os.Mkdir(shimDirectory, 0o700); err != nil {
		return "", fmt.Errorf("create go shim: %w", err)
	}
	self, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("find quality-gates: %w", err)
	}
	if err := os.Symlink(self, filepath.Join(shimDirectory, shimProgram)); err != nil {
		return "", fmt.Errorf("link go shim: %w", err)
	}
	return shimDirectory, nil
}
