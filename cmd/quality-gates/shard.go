package main

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/RenatoValentim/meet-flow/internal/mutation"
)

const (
	shardSeparator = "/"
	shardVariable  = "MUTATION_SHARD"
)

func mutantsInShard(mutants []mutation.Mutant, current shard) []mutation.Mutant {
	selected := make([]mutation.Mutant, 0, len(mutants)/current.total+1)
	for index, mutant := range mutants {
		if current.includes(index) {
			selected = append(selected, mutant)
		}
	}
	return selected
}

type shard struct {
	number int
	total  int
}

func parseShard(raw string) (shard, error) {
	if raw == "" {
		return shard{number: 1, total: 1}, nil
	}
	numberText, totalText, found := strings.Cut(raw, shardSeparator)
	number, numberErr := strconv.Atoi(numberText)
	total, totalErr := strconv.Atoi(totalText)
	if !found || numberErr != nil || totalErr != nil || total < 1 || number < 1 || number > total {
		return shard{}, fmt.Errorf("invalid mutation shard %q: want <number>/<total>", raw)
	}
	return shard{number: number, total: total}, nil
}

func (s shard) includes(index int) bool {
	return index%s.total == s.number-1
}

func (s shard) packagesOf(packages []string) []string {
	selected := make([]string, 0, len(packages)/s.total+1)
	for index, name := range packages {
		if s.includes(index) {
			selected = append(selected, name)
		}
	}
	return selected
}
