package mutation

import (
	"encoding/json"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"
)

const livedStatus = "LIVED"

// Survivor is a mutant no test detected.
type Survivor struct {
	File    string
	Line    int
	Mutator string
}

type survivorReport struct {
	Files []reportedFile `json:"files"`
}

type reportedFile struct {
	Name      string             `json:"file_name"`
	Mutations []reportedMutation `json:"mutations"`
}

type reportedMutation struct {
	Type   string `json:"type"`
	Status string `json:"status"`
	Line   int    `json:"line"`
}

// ParseSurvivors reads a Gremlins JSON report for the package in directory and returns its surviving
// mutants, with file paths relative to the repository root.
func ParseSurvivors(report io.Reader, directory string) ([]Survivor, error) {
	var parsed survivorReport
	if err := json.NewDecoder(report).Decode(&parsed); err != nil {
		return nil, fmt.Errorf("read mutation report: %w", err)
	}
	var survivors []Survivor
	for _, file := range parsed.Files {
		for _, mutation := range file.Mutations {
			if mutation.Status == livedStatus {
				survivors = append(survivors, Survivor{
					File: path.Join(directory, file.Name), Line: mutation.Line, Mutator: mutation.Type,
				})
			}
		}
	}
	return survivors, nil
}

// UnacceptedSurvivors returns the survivors whose file, mutator, and source line match no accepted
// entry. A survivor whose source line cannot be found is never accepted.
func UnacceptedSurvivors(survivors []Survivor, accepted []AcceptedSurvivor, sources []SourceFile) []Survivor {
	var unaccepted []Survivor
	for _, survivor := range survivors {
		source := sourceLine(sources, survivor)
		isAccepted := source != "" && slices.ContainsFunc(accepted, func(entry AcceptedSurvivor) bool {
			return entry.File == survivor.File && entry.Mutator == survivor.Mutator && entry.Source == source
		})
		if !isAccepted {
			unaccepted = append(unaccepted, survivor)
		}
	}
	return unaccepted
}

// StaleAcceptedSurvivors returns the entries whose source text does not appear on exactly one line of
// their file, so that an entry can never cover a line it was not written for.
func StaleAcceptedSurvivors(accepted []AcceptedSurvivor, sources []SourceFile) []AcceptedSurvivor {
	var stale []AcceptedSurvivor
	for _, entry := range accepted {
		matches := 0
		for _, line := range sourceLines(sources, entry.File) {
			if strings.TrimSpace(line) == entry.Source {
				matches++
			}
		}
		if matches != 1 {
			stale = append(stale, entry)
		}
	}
	return stale
}

func sourceLine(sources []SourceFile, survivor Survivor) string {
	lines := sourceLines(sources, survivor.File)
	if survivor.Line < 1 || survivor.Line > len(lines) {
		return ""
	}
	return strings.TrimSpace(lines[survivor.Line-1])
}

func sourceLines(sources []SourceFile, file string) []string {
	index := slices.IndexFunc(sources, func(source SourceFile) bool { return source.Path == file })
	if index < 0 {
		return nil
	}
	return strings.Split(sources[index].Content, "\n")
}
