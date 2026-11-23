package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/RenatoValentim/meet-flow/internal/mutation"
)

const acceptedSurvivorsPath = ".github/accepted-mutants.tsv"

func gremlinsReportPath(workDirectory string, index int) string {
	return filepath.Join(workDirectory, fmt.Sprintf("gremlins-%d.json", index))
}

func checkSurvivors(root string, plan mutationPlan, workDirectory string) error {
	if plan.mode != modeRoutine {
		return nil
	}
	accepted, err := loadAcceptedSurvivors(root)
	if err != nil {
		return err
	}
	survivors, err := reportedSurvivors(workDirectory, plan.targets)
	if err != nil {
		return err
	}
	files := make([]string, 0, len(survivors))
	for _, survivor := range survivors {
		files = append(files, survivor.File)
	}
	sources, err := readSources(root, files)
	if err != nil {
		return err
	}
	var problems []error
	for _, survivor := range mutation.UnacceptedSurvivors(survivors, accepted, sources) {
		problems = append(problems, fmt.Errorf(
			"%s:%d: %s survived: add a test that detects it, or record it in %s if no test can",
			survivor.File, survivor.Line, survivor.Mutator, acceptedSurvivorsPath))
	}
	return errors.Join(problems...)
}

func loadAcceptedSurvivors(root string) ([]mutation.AcceptedSurvivor, error) {
	file, err := os.Open(filepath.Join(root, acceptedSurvivorsPath))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("open accepted survivors: %w", err)
	}
	defer func() { _ = file.Close() }()
	return mutation.ParseAcceptedSurvivors(file)
}

func reportedSurvivors(workDirectory string, targets []string) ([]mutation.Survivor, error) {
	var survivors []mutation.Survivor
	for index, target := range targets {
		report, err := os.Open(gremlinsReportPath(workDirectory, index))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("open mutation report: %w", err)
		}
		found, err := mutation.ParseSurvivors(report, strings.TrimPrefix(target, relativePackage))
		_ = report.Close()
		if err != nil {
			return nil, err
		}
		survivors = append(survivors, found...)
	}
	return survivors, nil
}

func readSources(root string, files []string) ([]mutation.SourceFile, error) {
	unique := slices.Compact(slices.Sorted(slices.Values(files)))
	sources := make([]mutation.SourceFile, 0, len(unique))
	for _, name := range unique {
		content, err := os.ReadFile(filepath.Join(root, name))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("read source: %w", err)
		}
		sources = append(sources, mutation.SourceFile{Path: name, Content: string(content)})
	}
	return sources, nil
}

func staleAcceptedSurvivors(root string) []error {
	accepted, err := loadAcceptedSurvivors(root)
	if err != nil {
		return []error{err}
	}
	files := make([]string, 0, len(accepted))
	for _, entry := range accepted {
		files = append(files, entry.File)
	}
	sources, err := readSources(root, files)
	if err != nil {
		return []error{err}
	}
	var problems []error
	for _, entry := range mutation.StaleAcceptedSurvivors(accepted, sources) {
		problems = append(problems, fmt.Errorf(
			"accepted survivor %s %q must match exactly one line: update or remove it", entry.File, entry.Source))
	}
	return problems
}
