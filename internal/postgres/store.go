package postgres

import "github.com/jackc/pgx/v5/pgxpool"

// Store persists identity data in Postgres.
type Store struct {
	pool *pgxpool.Pool
}

// NewStore returns a Store that uses pool.
func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}
