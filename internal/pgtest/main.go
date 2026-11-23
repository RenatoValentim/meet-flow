// Package pgtest gives each test binary its own disposable Postgres and each test its own database.
package pgtest

import (
	"context"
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

// Main starts a disposable Postgres container, runs the tests, removes the container, and returns
// the exit code. It starts nothing for short, list, and fuzz runs, which do not use a database.
func Main(m *testing.M) int {
	flag.Parse()
	if testing.Short() || isListing() || isFuzzing() {
		return m.Run()
	}

	ctx := context.Background()
	container, err := startContainer(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "pgtest: %v\n", err)
		return failureExitCode
	}
	defer container.remove(ctx)

	if err := os.Setenv(adminDSNVariable, container.adminDSN); err != nil {
		fmt.Fprintf(os.Stderr, "pgtest: %v\n", err)
		return failureExitCode
	}
	return m.Run()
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
