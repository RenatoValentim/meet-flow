package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/changedpackages"
	"github.com/RenatoValentim/meet-flow/internal/pgtest"
)

const (
	modeRoutine = "routine"
	modeFull    = "full"

	summaryVariable = "GITHUB_STEP_SUMMARY"
)

type mutationPlan struct {
	mode        string
	targets     []string
	runsCatalog bool
}

func mutate(ctx context.Context, inv invocation) error {
	plan, err := planMutation(ctx, inv)
	if err != nil {
		return err
	}
	if !plan.runsCatalog {
		_, err := fmt.Fprintln(inv.stdout, "no Go package changed: skipping mutation testing")
		return err
	}
	started := time.Now()
	workDirectory, err := os.MkdirTemp("", "meet-flow-mutation-")
	if err != nil {
		return fmt.Errorf("create work directory: %w", err)
	}
	defer func() { _ = os.RemoveAll(workDirectory) }()

	dsn, err := provideServer(ctx)
	if err != nil {
		return err
	}
	goBinary, err := realGoBinary(ctx)
	if err != nil {
		return err
	}
	catalogErr := runCatalogMutants(ctx, inv, workDirectory, goBinary, dsn)
	tally, gremlinsErr := runGremlins(ctx, inv, plan, workDirectory, goBinary)
	report := tally.summary(plan.mode, time.Since(started).Round(time.Second).String())
	if err := publishSummary(inv, report); err != nil {
		return err
	}
	return errors.Join(catalogErr, gremlinsErr, tally.check())
}

func provideServer(ctx context.Context) (string, error) {
	dsn, err := pgtest.StartServer(ctx)
	if err != nil {
		return "", fmt.Errorf("pgtest: %w", err)
	}
	if err := os.Setenv(pgtest.ServerVariable, dsn); err != nil {
		return "", fmt.Errorf("provide test server: %w", err)
	}
	if err := os.Setenv(pgtest.ScopeVariable, strings.ToLower(rand.Text())+"_"); err != nil {
		return "", fmt.Errorf("scope test databases: %w", err)
	}
	return dsn, nil
}

func planMutation(ctx context.Context, inv invocation) (mutationPlan, error) {
	switch {
	case len(inv.args) == 2 && inv.args[1] == modeFull:
		return mutationPlan{mode: modeFull, targets: []string{moduleRootTarget}, runsCatalog: true}, nil
	case len(inv.args) == 3 && inv.args[1] == modeRoutine && inv.args[2] != "":
		files, err := changedFiles(ctx, inv.root, inv.args[2])
		if err != nil {
			return mutationPlan{}, err
		}
		selected := changedpackages.Select(files, func(directory string) bool {
			matches, err := filepath.Glob(filepath.Join(inv.root, directory, goFilePattern))
			return err == nil && len(matches) > 0
		})
		return mutationPlan{
			mode: modeRoutine, targets: mutationTargets(selected),
			runsCatalog: len(selected) > 0 || slices.Contains(files, catalogPath),
		}, nil
	}
	return mutationPlan{}, errUsage
}

func runCatalogMutants(ctx context.Context, inv invocation, workDirectory, goBinary, dsn string) error {
	mutants, err := loadCatalog(inv.root)
	if err != nil {
		return err
	}
	return catalogRunner{
		root: inv.root, workDirectory: workDirectory, stdout: inv.stdout,
		mutants: mutantRun{runGo: realGoRunner(goBinary, inv.root), reset: resetDatabases(dsn)},
	}.run(ctx, mutants)
}

func publishSummary(inv invocation, report string) error {
	if _, err := fmt.Fprintln(inv.stdout, report); err != nil {
		return fmt.Errorf("write summary: %w", err)
	}
	path := inv.getenv(summaryVariable)
	if path == "" {
		return nil
	}
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("open step summary: %w", err)
	}
	defer func() { _ = file.Close() }()
	if _, err := fmt.Fprintf(file, "## Mutation testing\n\n%s\n", report); err != nil {
		return fmt.Errorf("write step summary: %w", err)
	}
	return nil
}
