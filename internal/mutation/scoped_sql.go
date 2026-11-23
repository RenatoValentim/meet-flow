package mutation

import (
	"fmt"
	"path"
	"slices"
	"strings"
)

const (
	organizationColumn = "organization_id"
	migrationExtension = ".sql"
)

// SourceFile is a repository file checked for Organization-scoped SQL.
type SourceFile struct {
	Path    string
	Content string
}

// UncoveredScopedSQL returns a "path:line: text" entry for each Organization filter in Go source
// and each Row-Level Security statement in a migration that no catalog mutant of the same file
// targets. A plain column definition in a migration is not a filter and needs no mutant.
func UncoveredScopedSQL(sources []SourceFile, catalog []Mutant) []string {
	var uncovered []string
	for _, source := range sources {
		for index, line := range strings.Split(source.Content, "\n") {
			if isScopedStatement(source.Path, line) && !hasMutant(catalog, source.Path, line) {
				uncovered = append(uncovered, fmt.Sprintf("%s:%d: %s", source.Path, index+1, strings.TrimSpace(line)))
			}
		}
	}
	return uncovered
}

func isScopedStatement(file, line string) bool {
	lowered := strings.ToLower(line)
	if path.Ext(file) != migrationExtension {
		return strings.Contains(lowered, organizationColumn)
	}
	markers := []string{"create policy", "row level security", "using (", "with check ("}
	return slices.ContainsFunc(markers, func(marker string) bool {
		return strings.Contains(lowered, marker)
	})
}

func hasMutant(catalog []Mutant, file, line string) bool {
	return slices.ContainsFunc(catalog, func(mutant Mutant) bool {
		return mutant.File == file && strings.Contains(line, mutant.Original)
	})
}
