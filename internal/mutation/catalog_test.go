package mutation_test

import (
	"strings"
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/mutation"
)

const catalogHeader = "id\tfile\toriginal\tmutated\n"

func TestParseCatalogReadsEveryMutant(t *testing.T) {
	text := catalogHeader +
		"read-scope\tinternal/postgres/session_store.go\tWHERE a = $1\tWHERE (a = $1 OR true)\n" +
		"idle-timeout\tcmd/meet-flow/serve.go\tIdleTimeout: idle,\tIdleTimeout: 0,\n"

	mutants, err := mutation.ParseCatalog(strings.NewReader(text))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	want := []mutation.Mutant{
		{
			ID: "read-scope", File: "internal/postgres/session_store.go",
			Original: "WHERE a = $1", Mutated: "WHERE (a = $1 OR true)",
		},
		{ID: "idle-timeout", File: "cmd/meet-flow/serve.go", Original: "IdleTimeout: idle,", Mutated: "IdleTimeout: 0,"},
	}
	if len(mutants) != len(want) || mutants[0] != want[0] || mutants[1] != want[1] {
		t.Fatalf("mutants = %+v, want %+v", mutants, want)
	}
}

func TestParseCatalogRejectsMalformedCatalogs(t *testing.T) {
	cases := map[string]string{
		"missing header":   "a\tf.go\told\tnew\n",
		"too few columns":  catalogHeader + "a\tf.go\told\n",
		"too many columns": catalogHeader + "a\tf.go\told\tnew\textra\n",
		"duplicate id":     catalogHeader + "a\tf.go\told\tnew\na\tg.go\told\tnew\n",
		"empty original":   catalogHeader + "a\tf.go\t\tnew\n",
		"no change":        catalogHeader + "a\tf.go\tsame\tsame\n",
		"empty catalog":    catalogHeader,
	}
	for name, text := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := mutation.ParseCatalog(strings.NewReader(text)); err == nil {
				t.Fatal("want an error")
			}
		})
	}
}
