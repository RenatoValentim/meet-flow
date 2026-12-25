package main

import (
	"cmp"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	goSuffix   = ".go"
	testSuffix = "_test.go"
)

type sourceFile struct {
	name   string
	weight int64
}

type packageFiles map[string][]sourceFile

type workUnit struct {
	pkg    string
	file   string
	whole  bool
	weight int64
}

func everySource(root string, packages []string) (packageFiles, error) {
	sources := make(packageFiles, len(packages))
	for _, pkg := range packages {
		files, err := packageSources(filepath.Join(root, strings.TrimPrefix(pkg, relativePackage)))
		if err != nil {
			return nil, err
		}
		sources[pkg] = files
	}
	return sources, nil
}

// assignTargets divides the mutation work of the sources among the shards and returns the packages the
// current shard mutates, with the source files of each package that belong to other shards.
//
// A package that fits within an even share of the total source size is mutated whole by one shard.
// A larger package is split by source file, so no shard receives more than its share of a large
// package. Units are placed largest first on the least loaded shard, so the result is the same on
// every shard.
func assignTargets(sources packageFiles, current shard) ([]string, map[string][]string) {
	packages := slices.Sorted(maps.Keys(sources))
	var total int64
	for _, files := range sources {
		total += weightOf(files)
	}
	owned := make(map[string]map[string]bool)
	for _, unit := range placeUnits(workUnits(packages, sources, total, current.total), current.total)[current.number-1] {
		if owned[unit.pkg] == nil {
			owned[unit.pkg] = make(map[string]bool)
		}
		owned[unit.pkg][unit.file] = true
	}
	targets := make([]string, 0, len(owned))
	excluded := make(map[string][]string)
	for _, pkg := range packages {
		if owned[pkg] == nil {
			continue
		}
		targets = append(targets, pkg)
		if owned[pkg][""] {
			continue
		}
		for _, file := range sources[pkg] {
			if !owned[pkg][file.name] {
				excluded[pkg] = append(excluded[pkg], file.name)
			}
		}
	}
	return targets, excluded
}

func packageSources(directory string) ([]sourceFile, error) {
	entries, err := os.ReadDir(directory)
	if err != nil {
		return nil, fmt.Errorf("read package %s: %w", directory, err)
	}
	var files []sourceFile
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, goSuffix) || strings.HasSuffix(name, testSuffix) {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return nil, fmt.Errorf("stat %s: %w", name, err)
		}
		files = append(files, sourceFile{name: name, weight: info.Size()})
	}
	return files, nil
}

func weightOf(files []sourceFile) int64 {
	var total int64
	for _, file := range files {
		total += file.weight
	}
	return total
}

func workUnits(packages []string, sources packageFiles, total int64, shards int) []workUnit {
	var units []workUnit
	for _, pkg := range packages {
		weight := weightOf(sources[pkg])
		if weight*int64(shards) <= total {
			units = append(units, workUnit{pkg: pkg, whole: true, weight: weight})
			continue
		}
		for _, file := range sources[pkg] {
			units = append(units, workUnit{pkg: pkg, file: file.name, weight: file.weight})
		}
	}
	return units
}

func placeUnits(units []workUnit, shards int) [][]workUnit {
	slices.SortFunc(units, func(a, b workUnit) int {
		return cmp.Or(cmp.Compare(b.weight, a.weight), cmp.Compare(a.pkg, b.pkg), cmp.Compare(a.file, b.file))
	})
	placed := make([][]workUnit, shards)
	loads := make([]int64, shards)
	for _, unit := range units {
		lightest := 0
		for index, load := range loads {
			if load < loads[lightest] {
				lightest = index
			}
		}
		placed[lightest] = append(placed[lightest], unit)
		loads[lightest] += unit.weight
	}
	return placed
}
