package main

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/RenatoValentim/meet-flow/internal/changedpackages"
)

const (
	stagedFlag    = "--staged"
	goFilePattern = "*.go"
	pathSeparator = "\x00"
)

func changedPackages(ctx context.Context, inv invocation) error {
	if len(inv.args) != 2 {
		return errUsage
	}
	files, err := changedFiles(ctx, inv.root, inv.args[1])
	if err != nil {
		return err
	}
	selected := changedpackages.Select(files, func(directory string) bool {
		matches, err := filepath.Glob(filepath.Join(inv.root, directory, goFilePattern))
		return err == nil && len(matches) > 0
	})
	for _, pattern := range selected {
		if _, err := fmt.Fprintln(inv.stdout, pattern); err != nil {
			return fmt.Errorf("write package: %w", err)
		}
	}
	return nil
}

func changedFiles(ctx context.Context, root, reference string) ([]string, error) {
	arguments := []string{"-C", root, "diff", "--name-only", "--no-renames", "-z"}
	if reference == stagedFlag {
		arguments = append(arguments, "--cached")
	} else {
		arguments = append(arguments, "--end-of-options", reference+"...HEAD")
	}
	output, err := exec.CommandContext(ctx, "git", arguments...).Output()
	if err != nil {
		return nil, fmt.Errorf("list changed files against %s: %w", reference, err)
	}
	return strings.FieldsFunc(string(output), func(r rune) bool {
		return string(r) == pathSeparator
	}), nil
}
