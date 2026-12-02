package main

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
)

const (
	commandMutationIncident = "mutation-incident"
	incidentReport          = "report"
	incidentResolve         = "resolve"
	incidentAssertClear     = "assert-clear"
	incidentLabel           = "priority-full-mutation-failure"
	incidentColor           = "B60205"
	incidentTitle           = "Full mutation testing failed on main"
	gitHubCommand           = "gh"
	issueCommand            = "issue"
	mainHeadEndpoint        = "repos/{owner}/{repo}/commits/main"
)

func mutationIncident(ctx context.Context, inv invocation) error {
	switch {
	case len(inv.args) == 2 && inv.args[1] == incidentAssertClear:
		return assertNoIncident(ctx)
	case len(inv.args) == 3 && inv.args[1] == incidentReport:
		return reportIncident(ctx, inv.args[2])
	case len(inv.args) == 3 && inv.args[1] == incidentResolve:
		return resolveIncident(ctx, inv, inv.args[2])
	}
	return errUsage
}

func assertNoIncident(ctx context.Context) error {
	open, err := openIncidents(ctx)
	if err != nil {
		return err
	}
	if len(open) > 0 {
		return fmt.Errorf("deploy blocked: fix the full mutation failure in issue #%s", strings.Join(open, ", #"))
	}
	return nil
}

func reportIncident(ctx context.Context, commit string) error {
	open, err := openIncidents(ctx)
	if err != nil {
		return err
	}
	body := fmt.Sprintf("Full mutation testing failed on commit %s. Deploys stay blocked until a later "+
		"push to main passes it.", commit)
	if len(open) > 0 {
		_, err := gitHub(ctx, issueCommand, "comment", open[0], "--body", body)
		return err
	}
	if _, err := gitHub(ctx, "label", "create", incidentLabel, "--color", incidentColor,
		"--description", "Full mutation testing failed; deploys are blocked", "--force"); err != nil {
		return err
	}
	_, err = gitHub(ctx, issueCommand, "create", "--title", incidentTitle, "--label", incidentLabel, "--body", body)
	return err
}

func resolveIncident(ctx context.Context, inv invocation, commit string) error {
	head, err := gitHub(ctx, "api", mainHeadEndpoint, "--jq", ".sha")
	if err != nil {
		return err
	}
	if strings.TrimSpace(head) != commit {
		_, err := fmt.Fprintf(inv.stdout, "%s is no longer the tip of main: keeping any open incident\n", commit)
		return err
	}
	open, err := openIncidents(ctx)
	if err != nil {
		return err
	}
	for _, number := range open {
		comment := fmt.Sprintf("Full mutation testing passed on commit %s.", commit)
		if _, err := gitHub(ctx, issueCommand, "close", number, "--comment", comment); err != nil {
			return err
		}
	}
	return nil
}

func openIncidents(ctx context.Context) ([]string, error) {
	output, err := gitHub(ctx, issueCommand, "list", "--label", incidentLabel, "--state", "open",
		"--json", "number", "--jq", ".[].number")
	if err != nil {
		return nil, err
	}
	return strings.Fields(output), nil
}

func gitHub(ctx context.Context, arguments ...string) (string, error) {
	output, err := exec.CommandContext(ctx, gitHubCommand, arguments...).Output()
	if err != nil {
		return "", fmt.Errorf("gh %s: %w", arguments[0], err)
	}
	return string(output), nil
}
