package main

import (
	"context"
	"strings"
	"sync"

	"github.com/RenatoValentim/meet-flow/internal/directory"
)

type capturedMail struct {
	mu          sync.Mutex
	invitations []directory.InvitationMessage
	codes       []directory.EmailCodeMessage
}

func (c *capturedMail) SendInvitation(_ context.Context, message directory.InvitationMessage) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.invitations = append(c.invitations, message)
	return nil
}

func (c *capturedMail) SendEmailCode(_ context.Context, message directory.EmailCodeMessage) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.codes = append(c.codes, message)
	return nil
}

func (c *capturedMail) lastInvitation() directory.InvitationMessage {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.invitations[len(c.invitations)-1]
}

func (c *capturedMail) lastCode() directory.EmailCodeMessage {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.codes[len(c.codes)-1]
}

func (c *capturedMail) invitationCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.invitations)
}

func (c *capturedMail) codeCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.codes)
}

func tokenFromLink(link string) string {
	return strings.TrimPrefix(link, testBaseURL+"/invitations/")
}
