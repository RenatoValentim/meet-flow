package main

import (
	"slices"
	"strings"
	"testing"
)

func sizedFile(size int) string {
	return "package p\n" + strings.Repeat("/", size)
}

func assignmentFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, file := range []struct {
		name string
		size int
	}{
		{"internal/big/f1.go", 400}, {"internal/big/f2.go", 300}, {"internal/big/f3.go", 200},
		{"internal/big/f4.go", 100}, {"internal/big/f1_test.go", 5000}, {"internal/small/s.go", 50},
	} {
		writeFile(t, root, file.name, sizedFile(file.size))
	}
	return root
}

func sourcesOf(t *testing.T, root string, packages []string) packageFiles {
	t.Helper()
	sources, err := everySource(root, packages)
	if err != nil {
		t.Fatalf("read sources: %v", err)
	}
	return sources
}

func TestAssignmentSplitsALargePackageByFileAcrossShards(t *testing.T) {
	root := assignmentFixture(t)
	packages := []string{"./internal/big", "./internal/small"}

	sources := sourcesOf(t, root, packages)

	first, firstExcluded := assignTargets(sources, shard{number: 1, total: 2})
	second, secondExcluded := assignTargets(sources, shard{number: 2, total: 2})

	if want := []string{"./internal/big", "./internal/small"}; !slices.Equal(first, want) {
		t.Fatalf("first shard targets = %v, want %v", first, want)
	}
	if want := []string{"./internal/big"}; !slices.Equal(second, want) {
		t.Fatalf("second shard targets = %v, want %v", second, want)
	}
	if want := []string{"f2.go", "f3.go"}; !slices.Equal(firstExcluded["./internal/big"], want) {
		t.Fatalf("first shard excludes %v, want %v", firstExcluded["./internal/big"], want)
	}
	if want := []string{"f1.go", "f4.go"}; !slices.Equal(secondExcluded["./internal/big"], want) {
		t.Fatalf("second shard excludes %v, want %v", secondExcluded["./internal/big"], want)
	}
	if len(firstExcluded["./internal/small"]) != 0 {
		t.Fatalf("a package that fits one shard is split: %v", firstExcluded)
	}
}

func TestAssignmentKeepsPackagesThatFitOneShardWhole(t *testing.T) {
	root := t.TempDir()
	packages := []string{"./internal/a", "./internal/b", "./internal/c", "./internal/d"}
	for _, name := range packages {
		writeFile(t, root, strings.TrimPrefix(name, "./")+"/x.go", sizedFile(100))
		writeFile(t, root, strings.TrimPrefix(name, "./")+"/y.go", sizedFile(100))
	}
	var covered []string
	for number := 1; number <= 2; number++ {
		targets, excluded := assignTargets(sourcesOf(t, root, packages), shard{number: number, total: 2})
		if len(excluded) != 0 || len(targets) != 2 {
			t.Fatalf("shard %d targets %v, excluded %v, want two whole packages", number, targets, excluded)
		}
		covered = append(covered, targets...)
	}
	slices.Sort(covered)

	if !slices.Equal(covered, packages) {
		t.Fatalf("shards covered %v, want %v", covered, packages)
	}
}

func TestAssignmentRunsEverythingOnASingleShard(t *testing.T) {
	root := assignmentFixture(t)
	packages := []string{"./internal/big", "./internal/small"}

	targets, excluded := assignTargets(sourcesOf(t, root, packages), shard{number: 1, total: 1})

	if !slices.Equal(targets, packages) || len(excluded) != 0 {
		t.Fatalf("targets %v, excluded %v", targets, excluded)
	}
}

func TestAssignmentReportsAMissingPackage(t *testing.T) {
	if _, err := everySource(t.TempDir(), []string{"./internal/gone"}); err == nil {
		t.Fatal("want an error")
	}
}

func TestGremlinsArgumentsExcludeTheFilesOtherShardsOwn(t *testing.T) {
	got := strings.Join(gremlinsArguments("./internal/big", "report.json", []string{"f2.go", "a+b.go"}), " ")

	for _, want := range []string{`-E ^f2\.go$`, `-E ^a\+b\.go$`} {
		if !strings.Contains(got, want) {
			t.Errorf("arguments %q do not contain %q", got, want)
		}
	}
}
