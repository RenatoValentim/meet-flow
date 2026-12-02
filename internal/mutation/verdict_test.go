package mutation_test

import (
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/mutation"
)

func TestClassifySeparatesRealKillsFromOtherFailures(t *testing.T) {
	cases := []struct {
		name   string
		exit   int
		output string
		want   mutation.Verdict
	}{
		{"test failed", 1, "--- FAIL: TestLogin (0.01s)\nFAIL\n", mutation.Killed},
		{"test panicked", 2, "panic: boom\nFAIL\n", mutation.Killed},
		{"tests passed", 0, "ok  \texample/a\t0.1s\n", mutation.Survived},
		{"build failed", 1, "FAIL\texample/a [build failed]\n", mutation.NotViable},
		{"setup failed", 1, "FAIL\texample/a [setup failed]\n", mutation.NotViable},
		{"container failed", 1, "pgtest: start postgres container: refused\nFAIL\n", mutation.Infrastructure},
		{"admin connection", 1, "--- FAIL: TestA (0.1s)\n a_test.go:9: connect as admin: refused\n", mutation.Infrastructure},
		{"connections exhausted", 1, "--- FAIL: TestA\n sorry, too many clients already\n", mutation.Infrastructure},
		{"unexplained failure", 1, "signal: killed\n", mutation.Infrastructure},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := mutation.Classify(tc.exit, tc.output); got != tc.want {
				t.Fatalf("verdict = %s, want %s", got, tc.want)
			}
		})
	}
}
