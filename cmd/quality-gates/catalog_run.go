package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/RenatoValentim/meet-flow/internal/mutation"
)

const (
	overlayFlag    = "-overlay"
	timeoutFlag    = "-timeout"
	noCacheFlag    = "-count=1"
	catalogTimeout = "4m"
)

type catalogRunner struct {
	root          string
	workDirectory string
	stdout        io.Writer
	mutants       mutantRun
	impact        testImpact
}

type overlayFile struct {
	Replace map[string]string
}

func (c catalogRunner) run(ctx context.Context, mutants []mutation.Mutant) error {
	var problems []error
	killed := 0
	for index, mutant := range mutants {
		verdict, err := c.evaluate(ctx, index, mutant)
		if err != nil {
			problems = append(problems, err)
			continue
		}
		if _, err := fmt.Fprintf(c.stdout, "%-28s %s\n", mutant.ID, verdict); err != nil {
			return fmt.Errorf("write verdict: %w", err)
		}
		if verdict == mutation.Killed {
			killed++
			continue
		}
		problems = append(problems, fmt.Errorf("critical mutation %q: %s", mutant.ID, verdict))
	}
	if _, err := fmt.Fprintf(c.stdout, "%d of %d critical mutations killed\n", killed, len(mutants)); err != nil {
		return fmt.Errorf("write summary: %w", err)
	}
	return errors.Join(problems...)
}

func (c catalogRunner) evaluate(ctx context.Context, index int, mutant mutation.Mutant) (mutation.Verdict, error) {
	overlay, err := c.writeOverlay(index, mutant)
	if err != nil {
		return "", err
	}
	base := []string{goTestCommand, noCacheFlag, failFastFlag, timeoutFlag, catalogTimeout, overlayFlag, overlay}
	return c.mutants.stagedVerdict(ctx, base, c.impact.packagesFor(mutant.File)), nil
}

func (c catalogRunner) writeOverlay(index int, mutant mutation.Mutant) (string, error) {
	sourcePath, err := filepath.Abs(filepath.Join(c.root, mutant.File))
	if err != nil {
		return "", fmt.Errorf("resolve %s: %w", mutant.File, err)
	}
	source, err := os.ReadFile(sourcePath)
	if err != nil {
		return "", fmt.Errorf("critical mutation %q: %w", mutant.ID, err)
	}
	mutated, err := mutant.Apply(string(source))
	if err != nil {
		return "", err
	}
	replacement := filepath.Join(c.workDirectory, fmt.Sprintf("mutant-%d%s", index, filepath.Ext(mutant.File)))
	if err := os.WriteFile(replacement, []byte(mutated), 0o600); err != nil {
		return "", fmt.Errorf("write mutated source: %w", err)
	}
	content, err := json.Marshal(overlayFile{Replace: map[string]string{sourcePath: replacement}})
	if err != nil {
		return "", fmt.Errorf("encode overlay: %w", err)
	}
	overlay := filepath.Join(c.workDirectory, fmt.Sprintf("overlay-%d.json", index))
	if err := os.WriteFile(overlay, content, 0o600); err != nil {
		return "", fmt.Errorf("write overlay: %w", err)
	}
	return overlay, nil
}
