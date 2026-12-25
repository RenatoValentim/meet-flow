package main

import (
	"context"
	"slices"
	"strings"

	"github.com/RenatoValentim/meet-flow/internal/changedpackages"
	"github.com/RenatoValentim/meet-flow/internal/mutation"
)

const (
	modeChanged     = "changed"
	lintConfigFile  = ".golangci.yml"
	lintRulesPrefix = "internal/gorules/"

	testDataDirectory = "testdata/"
)

func isLintInput(file string) bool {
	return file == lintConfigFile || strings.HasPrefix(file, lintRulesPrefix)
}

func isTestInput(file string) bool {
	return strings.HasSuffix(file, testSuffix) || strings.Contains(file, testDataDirectory)
}

// mutationSelection is what one run mutates. The scope holds the packages whose critical mutants run.
// The sources hold the files Gremlins mutates. With a base, only the lines added since it are mutated.
type mutationSelection struct {
	mode    string
	base    string
	scope   []string
	sources packageFiles
}

func selectMutation(ctx context.Context, inv invocation, packages []string) (mutationSelection, error) {
	switch {
	case len(inv.args) == 2 && inv.args[1] == modeFull:
		sources, err := everySource(inv.root, mutationTargets(packages))
		return mutationSelection{mode: modeFull, scope: packages, sources: sources}, err
	case len(inv.args) == 3 && inv.args[1] == modeChanged:
		return selectChangedMutation(ctx, inv.root, inv.args[2], packages)
	}
	return mutationSelection{}, errUsage
}

func selectChangedMutation(ctx context.Context, root, base string, packages []string) (mutationSelection, error) {
	files, err := changedFiles(ctx, root, base)
	if err != nil {
		return mutationSelection{}, err
	}
	production := slices.DeleteFunc(files, func(file string) bool { return isLintInput(file) || isTestInput(file) })
	sources, err := sourcesWithAddedLines(ctx, root, base)
	if err != nil {
		return mutationSelection{}, err
	}
	changed := changedpackages.Select(production, holdsGoFiles(root))
	return mutationSelection{mode: modeChanged, base: base, scope: changedScope(changed, packages), sources: sources}, nil
}

func changedScope(changed, packages []string) []string {
	if slices.Contains(changed, everyPackage) {
		return packages
	}
	return slices.DeleteFunc(slices.Clone(packages), func(name string) bool {
		return !slices.Contains(changed, name)
	})
}

func (p mutationPlan) catalogMutants(root string, mutants []mutation.Mutant) []mutation.Mutant {
	inScope := slices.DeleteFunc(slices.Clone(mutants), func(mutant mutation.Mutant) bool {
		owners := changedpackages.Select([]string{mutant.File}, holdsGoFiles(root))
		return !slices.ContainsFunc(owners, func(owner string) bool { return slices.Contains(p.scope, owner) })
	})
	return mutantsInShard(inScope, p.shard)
}
