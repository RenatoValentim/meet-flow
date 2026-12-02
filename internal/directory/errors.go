// Package directory owns Memberships and Invitations.
package directory

import "errors"

var (
	// ErrOrganizationNotFound means no such Organization exists.
	ErrOrganizationNotFound = errors.New("organization not found")
	// ErrOrganizationNotPending means the Organization already left Pending.
	ErrOrganizationNotPending = errors.New("organization is not pending")
	// ErrInvitationStillValid means an unexpired Invitation is already outstanding.
	ErrInvitationStillValid = errors.New("an invitation is still valid")
	// ErrPlatformAdminCannotHoldMembership means the email or User belongs to a Platform Admin, who
	// never holds a Membership.
	ErrPlatformAdminCannotHoldMembership = errors.New("a platform admin cannot hold a membership")
	// ErrInvitationUnavailable means the Invitation is unknown, already used, or revoked.
	ErrInvitationUnavailable = errors.New("invitation unavailable")
	// ErrInvitationExpired means the Invitation lasted its 7 days.
	ErrInvitationExpired = errors.New("invitation expired")
	// ErrEmailCodeInvalid means the code does not match and the caller may try again.
	ErrEmailCodeInvalid = errors.New("email code invalid")
	// ErrEmailCodeNotActive means there is no live code: it was never sent, expired, was used, or
	// ran out of tries. A new code is required.
	ErrEmailCodeNotActive = errors.New("email code not active")
	// ErrProofInvalid means the proof of a confirmed email code is missing or wrong.
	ErrProofInvalid = errors.New("proof of email code invalid")
	// ErrAccountExists means the invited email already has a login.
	ErrAccountExists = errors.New("account already exists")
	// ErrInvalidName means the name is empty or longer than 120 characters.
	ErrInvalidName = errors.New("invalid name")
	// ErrInvalidJobTitle means the job title is longer than 120 characters.
	ErrInvalidJobTitle = errors.New("invalid job title")
	// ErrAccountNotSetUp means no password and authenticator were staged yet.
	ErrAccountNotSetUp = errors.New("account not set up")
	// ErrAuthenticatorCodeInvalid means the authenticator code was refused.
	ErrAuthenticatorCodeInvalid = errors.New("authenticator code invalid")
	// ErrInvalidInviteeEmail means the invited email is not a single email address.
	ErrInvalidInviteeEmail = errors.New("invalid invitee email")
	// ErrInvalidDepartmentRole means the role is not one of the Department roles.
	ErrInvalidDepartmentRole = errors.New("invalid department role")
	// ErrInvitationNotFound means no pending Invitation with that identifier is in the Organization.
	ErrInvitationNotFound = errors.New("invitation not found")
	// ErrExistingLoginRefused means the password or second factor of the existing login was refused.
	ErrExistingLoginRefused = errors.New("existing login refused")
	// ErrAlreadyMember means the User already holds an open Membership in the Organization.
	ErrAlreadyMember = errors.New("already a member")
	// ErrAccessDenied means the Access policy does not allow the action.
	ErrAccessDenied = errors.New("access denied")
	// ErrMembershipNotFound means no open Membership with that identifier is in the Organization.
	ErrMembershipNotFound = errors.New("membership not found")
	// ErrAssignmentNotFound means the Membership is not placed in that Department.
	ErrAssignmentNotFound = errors.New("department assignment not found")
	// ErrRecentSecondFactorRequired means the action needs a second factor from the last 15 minutes.
	ErrRecentSecondFactorRequired = errors.New("recent second factor required")
	// ErrInvalidOrganizationRole means the role is not an Organization role.
	ErrInvalidOrganizationRole = errors.New("invalid organization role")
	// ErrAuditorHoldsNoDepartment means an Organization Auditor would hold a Department Assignment.
	ErrAuditorHoldsNoDepartment = errors.New("an organization auditor holds no department assignment")
	// ErrInvalidMembershipStatus means the status is not active, suspended, or ended.
	ErrInvalidMembershipStatus = errors.New("invalid membership status")
	// ErrMembershipEnded means the Membership ended, which is permanent.
	ErrMembershipEnded = errors.New("membership ended")
	// ErrInvalidEndDate means the end date is not in the future.
	ErrInvalidEndDate = errors.New("invalid end date")
	// ErrMembershipStatusUnchanged means the Membership is already in that status.
	ErrMembershipStatusUnchanged = errors.New("membership status unchanged")
	// ErrHoldUnavailable means the Admin Recovery Hold link is unknown, used, or its hold ended.
	ErrHoldUnavailable = errors.New("admin recovery hold unavailable")
	// ErrAppointmentUnavailable means the appointment link is unknown, used, or expired.
	ErrAppointmentUnavailable = errors.New("admin appointment unavailable")
	// ErrOrganizationNotActive means the Organization is not Active.
	ErrOrganizationNotActive = errors.New("organization not active")
)
