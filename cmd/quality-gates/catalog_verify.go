package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/RenatoValentim/meet-flow/internal/mutation"
)

const (
	scopedSQLDirectory = "internal/postgres"
	sqlExtension       = ".sql"
	goExtension        = ".go"
	goTestSuffix       = "_test.go"
)

func catalogVerify(inv invocation) error {
	mutants, err := loadCatalog(inv.root)
	if err != nil {
		return err
	}
	var problems []error
	for _, mutant := range mutants {
		source, err := os.ReadFile(filepath.Join(inv.root, mutant.File))
		if err != nil {
			problems = append(problems, fmt.Errorf("mutant %q: %w", mutant.ID, err))
			continue
		}
		if _, err := mutant.Apply(string(source)); err != nil {
			problems = append(problems, err)
		}
	}
	sources, err := scopedSQLSources(inv.root)
	if err != nil {
		return err
	}
	for _, entry := range mutation.UncoveredScopedSQL(sources, mutants) {
		problems = append(problems, fmt.Errorf("add a critical mutation for %s", entry))
	}
	problems = append(problems, staleAcceptedSurvivors(inv.root)...)
	if len(problems) > 0 {
		return errors.Join(problems...)
	}
	if _, err := fmt.Fprintf(inv.stdout, "%d critical mutations are current\n", len(mutants)); err != nil {
		return fmt.Errorf("write result: %w", err)
	}
	return nil
}

func loadCatalog(root string) ([]mutation.Mutant, error) {
	file, err := os.Open(filepath.Join(root, catalogPath))
	if err != nil {
		return nil, fmt.Errorf("open catalog: %w", err)
	}
	defer func() { _ = file.Close() }()
	return mutation.ParseCatalog(file)
}

func scopedSQLSources(root string) ([]mutation.SourceFile, error) {
	var sources []mutation.SourceFile
	walkRoot := os.DirFS(root)
	err := fs.WalkDir(walkRoot, scopedSQLDirectory, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !isScopedSQLSource(name) {
			return nil
		}
		content, err := fs.ReadFile(walkRoot, name)
		if err != nil {
			return err
		}
		sources = append(sources, mutation.SourceFile{Path: name, Content: string(content)})
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("read SQL sources: %w", err)
	}
	return sources, nil
}

func isScopedSQLSource(name string) bool {
	extension := path.Ext(name)
	return extension == sqlExtension || extension == goExtension && !strings.HasSuffix(name, goTestSuffix)
}
