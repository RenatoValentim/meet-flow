package mutation_test

import (
	"strings"
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/mutation"
)

func TestUncoveredScopedSQLFlagsOrganizationFiltersWithoutAMutant(t *testing.T) {
	sources := []mutation.SourceFile{{
		Path:    "internal/postgres/department_store.go",
		Content: "const list = `SELECT id FROM departments\n  WHERE organization_id = $1`\n",
	}}

	got := mutation.UncoveredScopedSQL(sources, nil)

	if len(got) != 1 || !strings.Contains(got[0], "department_store.go:2") {
		t.Fatalf("uncovered = %v, want the filter on line 2", got)
	}
}

func TestUncoveredScopedSQLFlagsRowLevelSecurityWithoutAMutant(t *testing.T) {
	sources := []mutation.SourceFile{{
		Path: "internal/postgres/migrations/0002_departments.sql",
		Content: "ALTER TABLE departments ENABLE ROW LEVEL SECURITY;\n" +
			"CREATE POLICY isolate ON departments\n" +
			"  USING (organization_id = current_setting('app.organization')::uuid)\n" +
			"  WITH CHECK (organization_id = current_setting('app.organization')::uuid);\n",
	}}

	got := mutation.UncoveredScopedSQL(sources, nil)

	if len(got) != 4 {
		t.Fatalf("uncovered = %v, want the four Row-Level Security lines", got)
	}
}

func TestUncoveredScopedSQLIgnoresPlainColumnDefinitionsInMigrations(t *testing.T) {
	sources := []mutation.SourceFile{{
		Path:    "internal/postgres/migrations/0002_departments.sql",
		Content: "CREATE TABLE departments (\n  organization_id uuid NOT NULL\n);\n",
	}}

	if got := mutation.UncoveredScopedSQL(sources, nil); len(got) != 0 {
		t.Fatalf("uncovered = %v, want none", got)
	}
}

func TestUncoveredScopedSQLAcceptsALineWithACatalogMutant(t *testing.T) {
	path := "internal/postgres/department_store.go"
	sources := []mutation.SourceFile{{Path: path, Content: "WHERE organization_id = $1`\n"}}
	catalog := []mutation.Mutant{{ID: "scope", File: path, Original: "organization_id = $1", Mutated: "true"}}

	if got := mutation.UncoveredScopedSQL(sources, catalog); len(got) != 0 {
		t.Fatalf("uncovered = %v, want none", got)
	}
}

func TestUncoveredScopedSQLDoesNotAcceptAMutantOfAnotherFile(t *testing.T) {
	sources := []mutation.SourceFile{{Path: "internal/postgres/a.go", Content: "WHERE organization_id = $1`\n"}}
	catalog := []mutation.Mutant{{ID: "scope", File: "internal/postgres/b.go", Original: "organization_id = $1"}}

	if got := mutation.UncoveredScopedSQL(sources, catalog); len(got) != 1 {
		t.Fatalf("uncovered = %v, want the unmatched line", got)
	}
}
