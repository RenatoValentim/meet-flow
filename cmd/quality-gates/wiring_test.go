package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/pgtest"
)

func writeExecutable(t *testing.T, directory, name, script string) string {
	t.Helper()
	path := filepath.Join(directory, name)
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script+"\n"), 0o700); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
	return path
}

func environment(values map[string]string) func(string) string {
	return func(name string) string { return values[name] }
}

func moduleWithCatalogMutant(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeFile(t, root, "go.mod", "module example\n\ngo 1.24\n")
	writeFile(t, root, "internal/alpha/alpha.go", "package alpha\n\nfunc One() int { return 1 }\n")
	writeFile(t, root, "internal/alpha/alpha_test.go", "package alpha\n\nimport \"testing\"\n\n"+
		"func TestOne(t *testing.T) {\n\tif One() != 1 {\n\t\tt.Fatal(\"want 1\")\n\t}\n}\n")
	writeFile(t, root, catalogPath, catalogHeaderLine+"one\tinternal/alpha/alpha.go\treturn 1\treturn 2\n")
	return root
}

func TestIntegrationFullMutationKillsTheCatalogAndReportsItsRuntime(t *testing.T) {
	if testing.Short() {
		t.Skip("runs real tests against Postgres")
	}
	t.Setenv(pgtest.ScopeVariable, "")
	root := moduleWithCatalogMutant(t)
	gremlins := writeExecutable(t, t.TempDir(), "gremlins", `echo killed >>"$QUALITY_GATES_VERDICTS"`)
	summary := filepath.Join(t.TempDir(), "summary.md")
	var stdout, stderr bytes.Buffer

	code := run(context.Background(), invocation{
		args: []string{commandMutate, modeFull}, root: root, stdout: &stdout, stderr: &stderr,
		getenv: environment(map[string]string{
			gremlinsVariable: gremlins, summaryVariable: summary, pathVariable: os.Getenv(pathVariable),
		}),
	})

	if code != exitOK {
		t.Fatalf("exit %d\nstdout: %s\nstderr: %s", code, stdout.String(), stderr.String())
	}
	for _, want := range []string{"1 of 1 critical mutations killed", "mutation full: runtime", "killed 1"} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("output %q does not mention %q", stdout.String(), want)
		}
	}
	written, err := os.ReadFile(summary)
	if err != nil || !strings.Contains(string(written), "mutation full: runtime") {
		t.Fatalf("step summary = %q, %v", written, err)
	}
}

func TestRunGremlinsReportsAFailedRun(t *testing.T) {
	gremlins := writeExecutable(t, t.TempDir(), "gremlins", "exit 7")
	var output bytes.Buffer
	inv := invocation{
		root: t.TempDir(), stdout: &output, stderr: &output,
		getenv: environment(map[string]string{gremlinsVariable: gremlins, pathVariable: os.Getenv(pathVariable)}),
	}

	_, err := runGremlins(context.Background(), inv, mutationPlan{mode: modeRoutine, targets: []string{"./a"}}, t.TempDir(), "go")

	if err == nil || !strings.Contains(err.Error(), "gremlins on ./a") {
		t.Fatalf("error = %v", err)
	}
}

func TestPublishSummaryPrintsWithoutAStepSummary(t *testing.T) {
	var stdout bytes.Buffer
	inv := invocation{stdout: &stdout, getenv: environment(nil)}

	if err := publishSummary(inv, "mutation routine"); err != nil || !strings.Contains(stdout.String(), "mutation routine") {
		t.Fatalf("error %v, output %q", err, stdout.String())
	}
}

func TestPublishSummaryFailsOnAnUnwritableStepSummary(t *testing.T) {
	var stdout bytes.Buffer
	path := filepath.Join(t.TempDir(), "missing", "summary.md")
	inv := invocation{stdout: &stdout, getenv: environment(map[string]string{summaryVariable: path})}

	if err := publishSummary(inv, "mutation routine"); err == nil {
		t.Fatal("want an error")
	}
}

func TestSuiteFailuresPrintsTheFailedOutput(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "report.json", `{"Action":"output","Package":"a","Test":"TestB","Output":"broken\n"}`+"\n"+
		`{"Action":"fail","Package":"a","Test":"TestB"}`+"\n")

	code, stdout, stderr := invoke(t, root, commandSuiteFailures, filepath.Join(root, "report.json"))

	if code != exitOK || !strings.Contains(stdout, "broken") {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

func TestSuiteFailuresFailsOnAMissingReport(t *testing.T) {
	if code, _, _ := invoke(t, t.TempDir(), commandSuiteFailures, "missing.json"); code != exitFailure {
		t.Fatalf("exit %d", code)
	}
}
