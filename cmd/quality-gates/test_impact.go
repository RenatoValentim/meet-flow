package main

import (
	"context"
	"fmt"
	"os/exec"
	"path"
	"slices"
	"strings"

	"github.com/RenatoValentim/meet-flow/internal/mutation"
)

const (
	testBinarySuffix = ".test"
	impactFormat     = `{{.ImportPath}}{{"\t"}}{{join .Deps ","}}`
	currentDirectory = "."
	relativePackage  = "./"
)

type testImpact map[string][]string

func parseTestImpact(listing, module string) testImpact {
	impact := testImpact{}
	for line := range strings.Lines(listing) {
		importPath, dependencies, found := strings.Cut(strings.TrimSpace(line), "\t")
		tested, isTestBinary := strings.CutSuffix(importPath, testBinarySuffix)
		testedDirectory, inModule := strings.CutPrefix(tested, module+"/")
		if !found || !isTestBinary || !inModule {
			continue
		}
		for dependency := range strings.SplitSeq(dependencies, ",") {
			name, _, _ := strings.Cut(dependency, " ")
			if directory, ok := strings.CutPrefix(name, module+"/"); ok {
				impact.add(directory, relativePackage+testedDirectory)
			}
		}
	}
	return impact
}

func (i testImpact) add(directory, testedPackage string) {
	if !slices.Contains(i[directory], testedPackage) {
		i[directory] = append(i[directory], testedPackage)
	}
}

func (i testImpact) packagesFor(file string) []string {
	for directory := path.Dir(file); directory != currentDirectory; directory = path.Dir(directory) {
		packages, found := i[directory]
		if !found {
			continue
		}
		own := relativePackage + directory
		ordered := slices.DeleteFunc(slices.Clone(packages), func(name string) bool { return name == own })
		slices.Sort(ordered)
		if len(ordered) == len(packages) {
			return ordered
		}
		return append([]string{own}, ordered...)
	}
	return []string{everyPackage}
}

func loadTestImpact(ctx context.Context, goBinary, root string) (testImpact, error) {
	module, err := goOutput(ctx, goBinary, root, "list", "-m")
	if err != nil {
		return nil, err
	}
	listing, err := goOutput(ctx, goBinary, root, "list", "-test", "-f", impactFormat, everyPackage)
	if err != nil {
		return nil, err
	}
	return parseTestImpact(listing, strings.TrimSpace(module)), nil
}

func goOutput(ctx context.Context, goBinary, root string, arguments ...string) (string, error) {
	command := exec.CommandContext(ctx, goBinary, arguments...)
	command.Dir = root
	output, err := command.Output()
	if err != nil {
		return "", fmt.Errorf("go %s: %w", strings.Join(arguments, " "), err)
	}
	return string(output), nil
}

func (m mutantRun) stagedVerdict(ctx context.Context, base, impacted []string) mutation.Verdict {
	stages := [][]string{impacted[:1]}
	if len(impacted) > 1 {
		stages = append(stages, impacted[1:])
	}
	for _, stage := range stages {
		verdict := m.attempt(ctx, withFlag(slices.Concat(base, stage), skipFlag, fastTestsSkip))
		if verdict != mutation.Survived {
			return verdict
		}
	}
	return m.attempt(ctx, withFlag(slices.Concat(base, impacted), runFlag, slowTests))
}
