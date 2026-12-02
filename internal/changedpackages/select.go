// Package changedpackages decides which Go packages a set of changed files affects.
package changedpackages

import (
	"path"
	"slices"
	"strings"
)

const (
	everyPackage        = "./..."
	relativePrefix      = "./"
	repositoryRoot      = "."
	moduleFile          = "go.mod"
	checksumFile        = "go.sum"
	lintConfigFile      = ".golangci.yml"
	lintRulesPrefix     = "internal/gorules/"
	documentationSuffix = ".md"
)

// Select returns the import-style patterns of the packages affected by the changed
// repository-relative files, sorted and without repeats. A change to a shared build input
// selects every package. Files outside Go packages and documentation select nothing.
// isPackage reports whether a repository-relative directory currently holds Go files.
func Select(changed []string, isPackage func(directory string) bool) []string {
	selected := make([]string, 0, len(changed))
	for _, file := range changed {
		if isSharedBuildInput(file) {
			return []string{everyPackage}
		}
		if strings.HasSuffix(file, documentationSuffix) {
			continue
		}
		if directory, found := nearestPackage(path.Dir(file), isPackage); found {
			selected = append(selected, relativePrefix+directory)
		}
	}
	slices.Sort(selected)
	return slices.Compact(selected)
}

func isSharedBuildInput(file string) bool {
	inputs := []string{moduleFile, checksumFile, lintConfigFile}
	return slices.Contains(inputs, file) || strings.HasPrefix(file, lintRulesPrefix)
}

func nearestPackage(directory string, isPackage func(string) bool) (string, bool) {
	for directory != repositoryRoot {
		if isPackage(directory) {
			return directory, true
		}
		directory = path.Dir(directory)
	}
	return "", false
}
