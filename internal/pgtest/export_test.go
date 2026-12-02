package pgtest

import "context"

// DropDatabasesWithPrefix exposes the prefix-based drop so a test cannot remove other tests' databases.
func DropDatabasesWithPrefix(ctx context.Context, dsn, prefix string) error {
	return dropDatabasesWithPrefix(ctx, dsn, prefix)
}
