package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/mutation"
	"github.com/RenatoValentim/meet-flow/internal/pgtest"
)

func TestLinkGoShimPointsGoAtThisProgram(t *testing.T) {
	directory, err := linkGoShim(t.TempDir())
	if err != nil {
		t.Fatalf("link: %v", err)
	}

	target, err := os.Readlink(filepath.Join(directory, shimProgram))
	if err != nil {
		t.Fatalf("read link: %v", err)
	}
	self, err := os.Executable()
	if err != nil || target != self {
		t.Fatalf("shim points at %q, want %q (%v)", target, self, err)
	}
}

func TestShimPassesOtherCommandsToTheRealGo(t *testing.T) {
	var binary string
	var arguments []string
	replace := func(path string, argv, _ []string) error {
		binary, arguments = path, argv
		return errors.New("not replaced")
	}

	code := runShim(context.Background(), []string{"list", "./..."},
		environment(map[string]string{realGoVariable: "/real/go"}), replace)

	if code != shimInfrastructure || binary != "/real/go" || !slices.Equal(arguments, []string{"go", "list", "./..."}) {
		t.Fatalf("exit %d, binary %q, arguments %v", code, binary, arguments)
	}
}

func TestShimRecordsTheVerdictOfAMutantRun(t *testing.T) {
	directory := t.TempDir()
	realGo := writeExecutable(t, directory, "real-go", `echo "--- FAIL: TestA (0.00s)"; exit 1`)
	verdicts := filepath.Join(directory, "verdicts")

	code := runShim(context.Background(), []string{"test", "-failfast", "./internal/a"},
		environment(map[string]string{
			realGoVariable: realGo, verdictsVariable: verdicts,
			pgtest.ServerVariable: "postgres://postgres@127.0.0.1:1/postgres?connect_timeout=1",
		}), nil)

	recorded, err := os.ReadFile(verdicts)
	if err != nil {
		t.Fatalf("read verdicts: %v", err)
	}
	if code != shimInfrastructure || strings.TrimSpace(string(recorded)) != string(mutation.Infrastructure) {
		t.Fatalf("exit %d, recorded %q: an unreachable database must never count as a kill", code, recorded)
	}
}

func TestShimFailsWhenItCannotRecordAVerdict(t *testing.T) {
	realGo := writeExecutable(t, t.TempDir(), "real-go", "exit 0")

	code := runShim(context.Background(), []string{"test", "-failfast", "./internal/a"},
		environment(map[string]string{
			realGoVariable: realGo, verdictsVariable: filepath.Join(t.TempDir(), "missing", "verdicts"),
			pgtest.ServerVariable: "postgres://postgres@127.0.0.1:1/postgres?connect_timeout=1",
		}), nil)

	if code != shimInfrastructure {
		t.Fatalf("exit %d, want infrastructure", code)
	}
}

func TestRealGoRunnerReportsExitCodeAndOutput(t *testing.T) {
	directory := t.TempDir()
	binary := writeExecutable(t, directory, "tool", `echo "$1"; exit 4`)

	exit, output := realGoRunner(binary, directory)(context.Background(), []string{"hello"})

	if exit != 4 || strings.TrimSpace(output) != "hello" {
		t.Fatalf("exit %d, output %q", exit, output)
	}
}

func TestRealGoRunnerTreatsAMissingBinaryAsInfrastructure(t *testing.T) {
	exit, output := realGoRunner(filepath.Join(t.TempDir(), "missing"), "")(context.Background(), nil)

	if mutation.Classify(exit, output) != mutation.Infrastructure {
		t.Fatalf("exit %d, output %q", exit, output)
	}
}

func TestRealGoBinaryFindsTheToolchain(t *testing.T) {
	binary, err := realGoBinary(context.Background())
	if err != nil {
		t.Fatalf("find go: %v", err)
	}
	if info, err := os.Stat(binary); err != nil || info.IsDir() {
		t.Fatalf("binary %q: %v", binary, err)
	}
}
