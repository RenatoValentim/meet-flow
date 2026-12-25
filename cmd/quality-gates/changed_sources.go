package main

import (
	"context"
	"fmt"
	"os/exec"
	"path"
	"strconv"
	"strings"
)

// sourcesWithAddedLines returns the product source files that gained lines since base, weighted by how
// many they gained. A file that only lost lines has nothing to mutate.
func sourcesWithAddedLines(ctx context.Context, root, base string) (packageFiles, error) {
	output, err := exec.CommandContext(ctx, "git", "-C", root, "diff", "--numstat", "--no-renames", "-z",
		"--end-of-options", base+"...HEAD").Output()
	if err != nil {
		return nil, fmt.Errorf("count added lines against %s: %w", base, err)
	}
	sources := packageFiles{}
	for entry := range strings.SplitSeq(string(output), pathSeparator) {
		added, rest, _ := strings.Cut(entry, "\t")
		_, file, _ := strings.Cut(rest, "\t")
		lines, err := strconv.ParseInt(added, 10, 64)
		if err != nil || lines == 0 || !strings.HasSuffix(file, goSuffix) || isTestInput(file) {
			continue
		}
		pkg := relativePackage + path.Dir(file)
		if len(mutationTargets([]string{pkg})) == 0 {
			continue
		}
		sources[pkg] = append(sources[pkg], sourceFile{name: path.Base(file), weight: lines})
	}
	return sources, nil
}
