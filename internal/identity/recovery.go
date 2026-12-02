package identity

import "time"

// Recovery is a live password recovery and what its completion must check.
type Recovery struct {
	UserID           UserID
	Email            Email
	ExpiresAt        time.Time
	SealedSecret     []byte
	LastAcceptedStep int64
	StagedPassword   string
	StagedSecret     []byte
}

// NewPassword is what a completed recovery stores.
type NewPassword struct {
	Recovery     TokenHash
	User         UserID
	PasswordHash string
	Step         int64
	At           time.Time
	// ReplaceSecret makes SealedSecret the User's second factor; a nil SealedSecret means email codes.
	ReplaceSecret bool
	SealedSecret  []byte
}
