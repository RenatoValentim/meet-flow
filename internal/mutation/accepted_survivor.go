package mutation

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"
)

const (
	acceptedHeader  = "file\tmutator\tsource\treason"
	acceptedColumns = 4
)

// AcceptedSurvivor is a surviving mutant recorded as equivalent to the original code, identified by
// its file, its mutator, and the text of its source line.
type AcceptedSurvivor struct {
	File    string
	Mutator string
	Source  string
	Reason  string
}

// ParseAcceptedSurvivors reads a tab-separated list of accepted survivors. It returns an error when
// the list has no header, an entry lacks a column or a reason, or an entry is repeated.
func ParseAcceptedSurvivors(list io.Reader) ([]AcceptedSurvivor, error) {
	scanner := bufio.NewScanner(list)
	if !scanner.Scan() || scanner.Text() != acceptedHeader {
		return nil, errors.New("accepted survivors must start with their header")
	}
	var accepted []AcceptedSurvivor
	seen := make(map[AcceptedSurvivor]bool)
	for scanner.Scan() {
		entry, err := parseAcceptedSurvivor(scanner.Text())
		if err != nil {
			return nil, err
		}
		identity := AcceptedSurvivor{File: entry.File, Mutator: entry.Mutator, Source: entry.Source}
		if seen[identity] {
			return nil, fmt.Errorf("duplicate accepted survivor %q", scanner.Text())
		}
		seen[identity] = true
		accepted = append(accepted, entry)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read accepted survivors: %w", err)
	}
	return accepted, nil
}

func parseAcceptedSurvivor(line string) (AcceptedSurvivor, error) {
	columns := strings.Split(line, columnSplit)
	if len(columns) != acceptedColumns {
		return AcceptedSurvivor{}, fmt.Errorf("accepted survivor %q: want %d columns", line, acceptedColumns)
	}
	for _, column := range columns {
		if column == "" {
			return AcceptedSurvivor{}, fmt.Errorf("accepted survivor %q: every column is required", line)
		}
	}
	return AcceptedSurvivor{File: columns[0], Mutator: columns[1], Source: columns[2], Reason: columns[3]}, nil
}
