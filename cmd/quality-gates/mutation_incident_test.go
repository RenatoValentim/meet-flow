package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type fakeGitHub struct {
	calls string
	path  string
}

func newFakeGitHub(t *testing.T, openIssues, mainHead string) fakeGitHub {
	t.Helper()
	directory := t.TempDir()
	calls := filepath.Join(directory, "calls")
	script := `printf '%s\n' "$*" >>"` + calls + `"
case "$1 $2" in
  "issue list") printf '%s' "` + openIssues + `" ;;
  "api repos/{owner}/{repo}/commits/main") printf '%s' "` + mainHead + `" ;;
esac`
	writeExecutable(t, directory, "gh", script)
	return fakeGitHub{calls: calls, path: directory + string(os.PathListSeparator) + os.Getenv(pathVariable)}
}

func (f fakeGitHub) recorded(t *testing.T) string {
	t.Helper()
	content, err := os.ReadFile(f.calls)
	if err != nil {
		t.Fatalf("read calls: %v", err)
	}
	return string(content)
}

func runIncident(t *testing.T, github fakeGitHub, arguments ...string) (int, string) {
	t.Helper()
	t.Setenv(pathVariable, github.path)
	var stdout, stderr bytes.Buffer
	code := run(context.Background(), invocation{
		args: append([]string{commandMutationIncident}, arguments...), root: t.TempDir(),
		stdout: &stdout, stderr: &stderr, getenv: environment(nil),
	})
	return code, stdout.String() + stderr.String()
}

func TestIncidentReportOpensAPriorityIssue(t *testing.T) {
	github := newFakeGitHub(t, "", "")

	code, output := runIncident(t, github, incidentReport, "abc123")

	calls := github.recorded(t)
	if code != exitOK || !strings.Contains(calls, "issue create") ||
		!strings.Contains(calls, incidentLabel) || !strings.Contains(calls, "abc123") {
		t.Fatalf("exit %d, output %q, calls:\n%s", code, output, calls)
	}
}

func TestIncidentReportCommentsOnAnIssueThatIsAlreadyOpen(t *testing.T) {
	github := newFakeGitHub(t, "42", "")

	code, output := runIncident(t, github, incidentReport, "abc123")

	calls := github.recorded(t)
	if code != exitOK || strings.Contains(calls, "issue create") || !strings.Contains(calls, "issue comment 42") {
		t.Fatalf("exit %d, output %q, calls:\n%s", code, output, calls)
	}
}

func TestIncidentClearanceBlocksADeployWhileAnIssueIsOpen(t *testing.T) {
	code, output := runIncident(t, newFakeGitHub(t, "42", ""), incidentAssertClear)

	if code != exitFailure || !strings.Contains(output, "42") {
		t.Fatalf("exit %d, output %q", code, output)
	}
}

func TestIncidentClearancePassesWithNoOpenIssue(t *testing.T) {
	if code, output := runIncident(t, newFakeGitHub(t, "", ""), incidentAssertClear); code != exitOK {
		t.Fatalf("exit %d, output %q", code, output)
	}
}

func TestIncidentResolveClosesTheIssueWhenTheCurrentMainPassed(t *testing.T) {
	github := newFakeGitHub(t, "42", "abc123")

	code, output := runIncident(t, github, incidentResolve, "abc123")

	if calls := github.recorded(t); code != exitOK || !strings.Contains(calls, "issue close 42") {
		t.Fatalf("exit %d, output %q, calls:\n%s", code, output, calls)
	}
}

func TestIncidentResolveKeepsTheIssueWhenAnOlderCommitPassed(t *testing.T) {
	github := newFakeGitHub(t, "42", "newer456")

	code, output := runIncident(t, github, incidentResolve, "abc123")

	if calls := github.recorded(t); code != exitOK || strings.Contains(calls, "issue close") {
		t.Fatalf("exit %d, output %q, calls:\n%s", code, output, calls)
	}
}

func TestIncidentRejectsAnUnknownAction(t *testing.T) {
	if code, _ := runIncident(t, newFakeGitHub(t, "", ""), "unknown"); code != exitUsage {
		t.Fatalf("exit %d, want usage", code)
	}
}

func TestIncidentFailsWhenGitHubFails(t *testing.T) {
	directory := t.TempDir()
	writeExecutable(t, directory, "gh", "exit 1")
	github := fakeGitHub{path: directory + string(os.PathListSeparator) + os.Getenv(pathVariable)}

	if code, _ := runIncident(t, github, incidentAssertClear); code != exitFailure {
		t.Fatalf("exit %d: a failed lookup must block the deploy", code)
	}
}
