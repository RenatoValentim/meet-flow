package main

import (
	"os"
	"strings"
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/pgtest"
)

func TestMain(m *testing.M) {
	if err := isolateFromOuterRepository(); err != nil {
		_, _ = os.Stderr.WriteString(err.Error() + "\n")
		os.Exit(exitFailure)
	}
	os.Exit(pgtest.Main(m))
}

func isolateFromOuterRepository() error {
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		if strings.HasPrefix(name, "GIT_") {
			if err := os.Unsetenv(name); err != nil {
				return err
			}
		}
	}
	return nil
}

func TestIsolationClearsEveryInheritedGitVariable(t *testing.T) {
	inherited := []string{
		"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR", "GIT_OBJECT_DIRECTORY",
		"GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_PREFIX",
	}
	for _, name := range inherited {
		t.Setenv(name, "/outer/repository")
	}

	if err := isolateFromOuterRepository(); err != nil {
		t.Fatalf("isolate: %v", err)
	}

	for _, name := range inherited {
		if value, found := os.LookupEnv(name); found {
			t.Errorf("%s is still set to %q", name, value)
		}
	}
}
