// Package mutation models the versioned catalog of critical mutations and the verdict of a mutant.
package mutation

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"
)

const (
	catalogHeader  = "id\tfile\toriginal\tmutated"
	columnSplit    = "\t"
	catalogColumns = 4
)

// Mutant is one hand-written change the test suite must detect.
type Mutant struct {
	ID       string
	File     string
	Original string
	Mutated  string
}

// ParseCatalog reads a tab-separated catalog and returns its mutants, or an error when the catalog
// is malformed, empty, or repeats an identifier.
func ParseCatalog(catalog io.Reader) ([]Mutant, error) {
	scanner := bufio.NewScanner(catalog)
	if !scanner.Scan() || scanner.Text() != catalogHeader {
		return nil, errors.New("catalog must start with its header")
	}
	var mutants []Mutant
	seen := make(map[string]bool)
	for scanner.Scan() {
		mutant, err := parseMutant(scanner.Text())
		if err != nil {
			return nil, err
		}
		if seen[mutant.ID] {
			return nil, fmt.Errorf("duplicate mutant %q", mutant.ID)
		}
		seen[mutant.ID] = true
		mutants = append(mutants, mutant)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read catalog: %w", err)
	}
	if len(mutants) == 0 {
		return nil, errors.New("catalog has no mutants")
	}
	return mutants, nil
}

func parseMutant(line string) (Mutant, error) {
	columns := strings.Split(line, columnSplit)
	if len(columns) != catalogColumns {
		return Mutant{}, fmt.Errorf("catalog line %q: want %d columns", line, catalogColumns)
	}
	mutant := Mutant{ID: columns[0], File: columns[1], Original: columns[2], Mutated: columns[3]}
	if mutant.ID == "" || mutant.File == "" || mutant.Original == "" {
		return Mutant{}, fmt.Errorf("catalog line %q: id, file, and original are required", line)
	}
	if mutant.Original == mutant.Mutated {
		return Mutant{}, fmt.Errorf("mutant %q changes nothing", mutant.ID)
	}
	return mutant, nil
}
