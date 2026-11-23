package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const (
	catalogHeaderLine = "id\tfile\toriginal\tmutated\n"
	storeFile         = "internal/postgres/store.go"
)

func invoke(t *testing.T, root string, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := run(context.Background(), invocation{
		args: args, root: root, stdout: &stdout, stderr: &stderr,
		getenv: func(string) string { return "" },
	})
	return code, stdout.String(), stderr.String()
}

func writeFile(t *testing.T, root, name, content string) {
	t.Helper()
	full := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatalf("create directory: %v", err)
	}
	if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
}

func git(t *testing.T, root string, args ...string) {
	t.Helper()
	command := exec.Command("git", append([]string{"-C", root}, args...)...)
	command.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, output)
	}
}

func repository(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeFile(t, root, "go.mod", "module example\n")
	writeFile(t, root, "internal/alpha/alpha.go", "package alpha\n")
	writeFile(t, root, "internal/beta/beta.go", "package beta\n")
	writeFile(t, root, "README.md", "readme\n")
	git(t, root, "init", "--quiet", "--initial-branch=main")
	git(t, root, "add", ".")
	git(t, root, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "--quiet", "-m", "base")
	return root
}

func TestChangedPackagesListsOnlyTheStagedPackage(t *testing.T) {
	root := repository(t)
	writeFile(t, root, "internal/alpha/alpha.go", "package alpha\n\nconst A = 1\n")
	writeFile(t, root, "internal/beta/beta.go", "package beta\n\nconst Unstaged = 1\n")
	git(t, root, "add", "internal/alpha/alpha.go")

	code, stdout, stderr := invoke(t, root, "changed-packages", "--staged")

	if code != exitOK || stdout != "./internal/alpha\n" {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

func TestChangedPackagesIsEmptyForADocumentationCommit(t *testing.T) {
	root := repository(t)
	writeFile(t, root, "README.md", "changed\n")
	git(t, root, "add", "README.md")

	code, stdout, stderr := invoke(t, root, "changed-packages", "--staged")

	if code != exitOK || stdout != "" {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

func TestChangedPackagesComparesAgainstABaseRevision(t *testing.T) {
	root := repository(t)
	git(t, root, "checkout", "--quiet", "-b", "ticket")
	writeFile(t, root, "internal/beta/beta.go", "package beta\n\nconst B = 1\n")
	git(t, root, "add", ".")
	git(t, root, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "--quiet", "-m", "change")

	code, stdout, stderr := invoke(t, root, "changed-packages", "main")

	if code != exitOK || stdout != "./internal/beta\n" {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

func TestChangedPackagesFailsOnAnUnknownRevision(t *testing.T) {
	code, _, stderr := invoke(t, repository(t), "changed-packages", "no-such-revision")

	if code != exitFailure || stderr == "" {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
}

func TestSuiteLevelPassesWhenTheLevelPassed(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "report.json", `{"Action":"pass","Package":"a","Test":"TestFunctionalA"}`+"\n")

	code, stdout, stderr := invoke(t, root, "suite-level", "functional", filepath.Join(root, "report.json"))

	if code != exitOK || !strings.Contains(stdout, "functional: 1 passed") {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

func TestSuiteLevelNamesTheFailedTests(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "report.json", `{"Action":"fail","Package":"a","Test":"TestFunctionalBroken"}`+"\n")

	code, _, stderr := invoke(t, root, "suite-level", "functional", filepath.Join(root, "report.json"))

	if code != exitFailure || !strings.Contains(stderr, "TestFunctionalBroken") {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
}

func TestSuiteLevelFailsWhenTheLevelHasNoTests(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "report.json", `{"Action":"pass","Package":"a","Test":"TestUnit"}`+"\n")

	code, _, stderr := invoke(t, root, "suite-level", "acceptance", filepath.Join(root, "report.json"))

	if code != exitFailure || !strings.Contains(stderr, "no acceptance tests") {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
}

func TestSuiteLevelFailsOnAMissingReport(t *testing.T) {
	code, _, stderr := invoke(t, t.TempDir(), "suite-level", "unit", "missing.json")

	if code != exitFailure || stderr == "" {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
}

func catalogRepository(t *testing.T, store, catalog string) string {
	t.Helper()
	root := t.TempDir()
	writeFile(t, root, storeFile, store)
	writeFile(t, root, catalogPath, catalogHeaderLine+catalog)
	return root
}

func TestCatalogVerifyAcceptsACurrentCatalog(t *testing.T) {
	root := catalogRepository(t, "const q = `SELECT 1 WHERE organization_id = $1`\n",
		"scope\t"+storeFile+"\torganization_id = $1\ttrue\n")

	code, stdout, stderr := invoke(t, root, "catalog-verify")

	if code != exitOK || !strings.Contains(stdout, "1 critical mutations") {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

func TestCatalogVerifyRejectsAMutantWhoseTextIsGone(t *testing.T) {
	root := catalogRepository(t, "const q = `SELECT 1`\n", "stale\t"+storeFile+"\tWHERE gone\ttrue\n")

	code, _, stderr := invoke(t, root, "catalog-verify")

	if code != exitFailure || !strings.Contains(stderr, "stale") {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
}

func TestCatalogVerifyRequiresAMutantForNewOrganizationScopedSQL(t *testing.T) {
	root := catalogRepository(t,
		"const a = `SELECT 1 WHERE id = $1`\nconst b = `SELECT 2 WHERE organization_id = $1`\n",
		"other\t"+storeFile+"\tid = $1`\ttrue`\n")
	writeFile(t, root, "internal/postgres/other.go", "const c = `DELETE FROM t WHERE organization_id = $2`\n")

	code, _, stderr := invoke(t, root, "catalog-verify")

	if code != exitFailure || !strings.Contains(stderr, "other.go:1") {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
}

func TestCatalogVerifyRequiresAMutantForANewRowLevelSecurityPolicy(t *testing.T) {
	root := catalogRepository(t, "const q = `SELECT 1`\n", "one\t"+storeFile+"\tSELECT 1\tSELECT 2\n")
	writeFile(t, root, "internal/postgres/migrations/0002_rls.sql", "CREATE POLICY isolate ON t USING (true);\n")

	code, _, stderr := invoke(t, root, "catalog-verify")

	if code != exitFailure || !strings.Contains(stderr, "0002_rls.sql:1") {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
}

func TestCatalogVerifyIgnoresTestFiles(t *testing.T) {
	root := catalogRepository(t, "const q = `SELECT 1`\n", "one\t"+storeFile+"\tSELECT 1\tSELECT 2\n")
	writeFile(t, root, "internal/postgres/store_test.go", "const f = `WHERE organization_id = $1`\n")

	if code, _, stderr := invoke(t, root, "catalog-verify"); code != exitOK {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
}

func TestUnknownCommandShowsUsage(t *testing.T) {
	code, _, stderr := invoke(t, t.TempDir(), "unknown")

	if code != exitUsage || !strings.Contains(stderr, "usage:") {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
}
