package main

import (
	"context"
	"strings"
	"sync"

	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/identity"
)

type capturedMail struct {
	mu          sync.Mutex
	invitations []directory.InvitationMessage
	codes       []directory.EmailCodeMessage
	loginCodes  []identity.LoginCodeMessage
	notices     []directory.AssignmentNoticeMessage
}

func (c *capturedMail) SendAssignmentNotice(_ context.Context, message directory.AssignmentNoticeMessage) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.notices = append(c.notices, message)
	return nil
}

func (c *capturedMail) assignmentNotices() []directory.AssignmentNoticeMessage {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]directory.AssignmentNoticeMessage(nil), c.notices...)
}

func (c *capturedMail) SendLoginCode(_ context.Context, message identity.LoginCodeMessage) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.loginCodes = append(c.loginCodes, message)
	return nil
}

func (c *capturedMail) lastLoginCode() identity.LoginCodeMessage {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.loginCodes[len(c.loginCodes)-1]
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
