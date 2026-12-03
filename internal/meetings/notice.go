package meetings

import (
	"time"

	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

// NoticeSource tells whose Recording Notice is in effect.
type NoticeSource string

const (
	// NoticeSourceOrganization is a Recording Notice published by the Organization.
	NoticeSourceOrganization NoticeSource = "organization"
	// NoticeSourcePlatform is the platform's default Recording Notice.
	NoticeSourcePlatform NoticeSource = "platform"
)

// NoticeID identifies a published Recording Notice version. It is a random identifier and never changes.
type NoticeID string

// Notice is one published, immutable version of a Recording Notice. Version counts from 1 within its
// source.
type Notice struct {
	ID          NoticeID
	Version     int
	Source      NoticeSource
	Text        string
	PublishedAt time.Time
}

// NewNotice is a Recording Notice version ready to be stored. Organization is empty for the
// platform's default.
type NewNotice struct {
	ID           NoticeID
	Organization organizations.ID
	Text         string
	PublishedBy  identity.UserID
	PublishedAt  time.Time
}
