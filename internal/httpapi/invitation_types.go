package httpapi

import "time"

type inviteRequest struct {
	Email string `json:"email"`
}

type invitationSentResponse struct {
	InvitationID string    `json:"invitation_id"`
	ExpiresAt    time.Time `json:"expires_at"`
}

type invitationViewResponse struct {
	OrganizationName string    `json:"organization_name"`
	DepartmentName   string    `json:"department_name,omitempty"`
	Role             string    `json:"role"`
	InvitedBy        string    `json:"invited_by"`
	ExpiresAt        time.Time `json:"expires_at"`
}

type confirmCodeRequest struct {
	Code string `json:"code"`
}

type proofResponse struct {
	ProofToken string `json:"proof_token"`
	HasLogin   bool   `json:"has_login"`
}

type loginAcceptanceRequest struct {
	Name     string `json:"name"`
	JobTitle string `json:"job_title"`
	Password string `json:"password"`
	Code     string `json:"code"`
}

type accountRequest struct {
	Name         string `json:"name"`
	JobTitle     string `json:"job_title"`
	Password     string `json:"password"`
	SecondFactor string `json:"second_factor"`
}

type authenticatorResponse struct {
	SecondFactor     string `json:"second_factor"`
	AuthenticatorURI string `json:"authenticator_uri,omitempty"`
}

type acceptRequest struct {
	Code string `json:"code"`
}
