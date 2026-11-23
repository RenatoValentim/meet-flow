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
	shard       shard
}

func (p mutationPlan) label() string {
	if p.shard.total == 1 {
		return p.mode
	}
	return fmt.Sprintf("%s shard %d/%d", p.mode, p.shard.number, p.shard.total)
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
	catalogErr := runCatalogMutants(ctx, inv, plan, workDirectory, goBinary, dsn)
	tally, gremlinsErr := runGremlins(ctx, inv, plan, workDirectory, goBinary)
	report := tally.summary(plan.label(), time.Since(started).Round(time.Second).String())
	if err := publishSummary(inv, report); err != nil {
		return err
	}
	return errors.Join(catalogErr, gremlinsErr, tally.check(), checkSurvivors(inv.root, plan, workDirectory))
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
	current, err := parseShard(inv.getenv(shardVariable))
	if err != nil {
		return mutationPlan{}, err
	}
	switch {
	case len(inv.args) == 2 && inv.args[1] == modeFull:
		packages, err := modulePackages(ctx, inv.root)
		if err != nil {
			return mutationPlan{}, err
		}
		targets := current.packagesOf(mutationTargets(packages))
		return mutationPlan{mode: modeFull, targets: targets, runsCatalog: true, shard: current}, nil
	case len(inv.args) == 3 && inv.args[1] == modeRoutine && inv.args[2] != "":
		return planRoutine(ctx, inv, current)
	}
	return mutationPlan{}, errUsage
}

func planRoutine(ctx context.Context, inv invocation, current shard) (mutationPlan, error) {
	files, err := changedFiles(ctx, inv.root, inv.args[2])
	if err != nil {
		return mutationPlan{}, err
	}
	selected := changedpackages.Select(files, func(directory string) bool {
		matches, err := filepath.Glob(filepath.Join(inv.root, directory, goFilePattern))
		return err == nil && len(matches) > 0
	})
	runsCatalog := len(selected) > 0 || slices.Contains(files, catalogPath)
	if slices.Contains(selected, everyPackage) {
		if selected, err = modulePackages(ctx, inv.root); err != nil {
			return mutationPlan{}, err
		}
	}
	return mutationPlan{
		mode: modeRoutine, targets: current.packagesOf(mutationTargets(selected)),
		runsCatalog: runsCatalog, shard: current,
	}, nil
}

func modulePackages(ctx context.Context, root string) ([]string, error) {
	module, err := goOutput(ctx, shimProgram, root, "list", "-m")
	if err != nil {
		return nil, err
	}
	listing, err := goOutput(ctx, shimProgram, root, "list", everyPackage)
	if err != nil {
		return nil, err
	}
	var packages []string
	for name := range strings.FieldsSeq(listing) {
		if directory, found := strings.CutPrefix(name, strings.TrimSpace(module)+"/"); found {
			packages = append(packages, relativePackage+directory)
		}
	}
	slices.Sort(packages)
	return packages, nil
}

func runCatalogMutants(
	ctx context.Context, inv invocation, plan mutationPlan, workDirectory, goBinary, dsn string,
) error {
	mutants, err := loadCatalog(inv.root)
	if err != nil {
		return err
	}
	impact, err := loadTestImpact(ctx, goBinary, inv.root)
	if err != nil {
		return err
	}
	return catalogRunner{
		root: inv.root, workDirectory: workDirectory, stdout: inv.stdout, impact: impact,
		mutants: mutantRun{runGo: realGoRunner(goBinary, inv.root), reset: resetDatabases(dsn)},
	}.run(ctx, mutantsInShard(mutants, plan.shard))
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
