package postgres_test

import "github.com/RenatoValentim/meet-flow/internal/identity"

func identityEmail(raw string) identity.Email { return identity.Email(raw) }
