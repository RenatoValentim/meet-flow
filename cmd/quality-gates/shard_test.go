package main

import "testing"

func TestParseShardDefaultsToTheWholeRun(t *testing.T) {
	got, err := parseShard("")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	if got != (shard{number: 1, total: 1}) {
		t.Fatalf("shard = %+v", got)
	}
}

func TestParseShardReadsNumberAndTotal(t *testing.T) {
	got, err := parseShard("2/3")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	if got != (shard{number: 2, total: 3}) {
		t.Fatalf("shard = %+v", got)
	}
}

func TestParseShardRejectsAnInvalidShard(t *testing.T) {
	for _, raw := range []string{"0/3", "4/3", "1/0", "-1/3", "a/b", "2", "1/2/3"} {
		if _, err := parseShard(raw); err == nil {
			t.Errorf("parseShard(%q): want an error", raw)
		}
	}
}

func TestShardsCoverEveryItemExactlyOnce(t *testing.T) {
	const items, total = 17, 3
	for index := range items {
		owners := 0
		for number := 1; number <= total; number++ {
			if (shard{number: number, total: total}).includes(index) {
				owners++
			}
		}
		if owners != 1 {
			t.Fatalf("item %d belongs to %d shards, want exactly one", index, owners)
		}
	}
}
