// Package pgtest gives each test binary its own disposable Postgres and each test its own database.
package pgtest

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"testing"
)

const (
	adminDSNVariable = "MEET_FLOW_TEST_POSTGRES_DSN"
	listFlag         = "test.list"
	fuzzFlag         = "test.fuzz"
	fuzzWorkerFlag   = "test.fuzzworker"
	enabledFlagValue = "true"
	failureExitCode  = 1
)

// Main runs the tests against one disposable Postgres shared by every test binary of the same
// test run, and returns the exit code. The container is removed by the Testcontainers reaper once
// the last binary of the run exits, including when it is killed. Main starts nothing for short,
// list, and fuzz runs, which do not use a database, or when a server is already provided through
// MEET_FLOW_TEST_POSTGRES_DSN.
func Main(m *testing.M) int {
	flag.Parse()
	if testing.Short() || isListing() || isFuzzing() {
		return m.Run()
	}

	dsn, err := StartServer(context.Background())
	if err != nil {
		fmt.Fprintf(os.Stderr, "pgtest: %v\n", err)
		return failureExitCode
	}

	template := newDatabaseName()
	if err := errors.Join(os.Setenv(adminDSNVariable, dsn), os.Setenv(templateVariable, template)); err != nil {
		fmt.Fprintf(os.Stderr, "pgtest: %v\n", err)
		return failureExitCode
	}
	code := m.Run()
	if err := dropDatabasesWithPrefix(context.Background(), dsn, template); err != nil {
		fmt.Fprintf(os.Stderr, "pgtest: drop the migrated template: %v\n", err)
	}
	return code
}

func isListing() bool {
	return flagValue(listFlag) != ""
}

func isFuzzing() bool {
	return flagValue(fuzzFlag) != "" || flagValue(fuzzWorkerFlag) == enabledFlagValue
}

func flagValue(name string) string {
	registered := flag.Lookup(name)
	if registered == nil {
		return ""
	}
	return registered.Value.String()
}
