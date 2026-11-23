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

	var failures []error
	for index, target := range plan.targets {
		report := filepath.Join(workDirectory, fmt.Sprintf("gremlins-%d.json", index))
		command := exec.CommandContext(ctx, binary, gremlinsArguments(target, plan.mode == modeFull, report)...)
		command.Dir, command.Stdout, command.Stderr, command.Env = inv.root, inv.stdout, inv.stderr, environment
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
