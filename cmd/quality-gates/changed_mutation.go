package main

import (
	"context"
	"slices"

	"github.com/RenatoValentim/meet-flow/internal/changedpackages"
	"github.com/RenatoValentim/meet-flow/internal/mutation"
)

const modeChanged = "changed"

func mutationScope(ctx context.Context, inv invocation, packages []string) (string, []string, error) {
	switch {
	case len(inv.args) == 2 && inv.args[1] == modeFull:
		return modeFull, packages, nil
	case len(inv.args) == 3 && inv.args[1] == modeChanged:
		changed, err := selectChangedPackages(ctx, inv.root, inv.args[2])
		if err != nil {
			return "", nil, err
		}
		return modeChanged, changedScope(changed, packages), nil
	}
	return "", nil, errUsage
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
