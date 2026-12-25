package pgtest_test

import (
	"context"
	"sync"
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/pgtest"
)

const appliedVersions = "SELECT count(*) FROM schema_migrations"

func TestIntegrationMigratedDatabasesHaveTheSchemaAndAreIsolatedFromEachOther(t *testing.T) {
	ctx := context.Background()
	first := connect(ctx, t, pgtest.MigratedDatabase(t))
	second := connect(ctx, t, pgtest.MigratedDatabase(t))

	if _, err := first.Exec(ctx, "DELETE FROM schema_migrations"); err != nil {
		t.Fatalf("change the first: %v", err)
	}

	var versions int
	if err := second.QueryRow(ctx, appliedVersions).Scan(&versions); err != nil {
		t.Fatalf("read the second: %v", err)
	}
	if versions == 0 {
		t.Fatal("the second database has no schema, or shares the first one's rows")
	}
}

func TestIntegrationMigratedDatabasesCanBeAskedForAtTheSameTime(t *testing.T) {
	ctx := context.Background()
	var group sync.WaitGroup
	for range 8 {
		group.Go(func() {
			var versions int
			if err := connect(ctx, t, pgtest.MigratedDatabase(t)).QueryRow(ctx, appliedVersions).Scan(&versions); err != nil || versions == 0 {
				t.Errorf("versions %d, error %v", versions, err)
			}
		})
	}
	group.Wait()
}
