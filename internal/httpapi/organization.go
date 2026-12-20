package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

// OrganizationManager runs the Organization operations of Platform Admins.
type OrganizationManager interface {
	Create(
		ctx context.Context, actor identity.UserID, input organizations.NewOrganization,
	) (organizations.Organization, error)
	PlatformAuditRecords(ctx context.Context, actor identity.UserID) ([]audit.Record, error)
	ChangeStatus(ctx context.Context, actor identity.UserID, id organizations.ID, status string) (organizations.Status, error)
}

type organizationRequest struct {
	Name         string `json:"name"`
	TimeZone     string `json:"time_zone"`
	ContactEmail string `json:"contact_email"`
}

type organizationResponse struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	TimeZone     string    `json:"time_zone"`
	ContactEmail string    `json:"contact_email"`
	Status       string    `json:"status"`
	CreatedAt    time.Time `json:"created_at"`
}

type auditRecordResponse struct {
	ID             string    `json:"id"`
	ActorID        string    `json:"actor_id"`
	Action         string    `json:"action"`
	OrganizationID string    `json:"organization_id"`
	OccurredAt     time.Time `json:"occurred_at"`
	MeetingID      string    `json:"meeting_id,omitempty"`
	ChangedFields  []string  `json:"changed_fields,omitempty"`
}

type auditRecordsResponse struct {
	AuditRecords []auditRecordResponse `json:"audit_records"`
}

func (a *api) authenticateRequest(w http.ResponseWriter, r *http.Request) (identity.CurrentSession, bool) {
	token, ok := sessionToken(r)
	if !ok {
		a.writeFailure(w, r, identity.ErrUnauthenticated)
		return identity.CurrentSession{}, false
	}
	session, err := a.authenticator.Authenticate(r.Context(), token)
	if err != nil {
		a.writeFailure(w, r, err)
		return identity.CurrentSession{}, false
	}
	return session, true
}

func (a *api) createOrganization(w http.ResponseWriter, r *http.Request) {
	session, ok := a.authenticateRequest(w, r)
	if !ok {
		return
	}
	var request organizationRequest
	if !decodeStrict(w, r, &request) {
		return
	}
	organization, err := a.organizations.Create(r.Context(), session.UserID, organizations.NewOrganization{
		Name:         request.Name,
		TimeZone:     request.TimeZone,
		ContactEmail: request.ContactEmail,
	})
	if err != nil {
		a.writeFailure(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toOrganizationResponse(organization))
}

func toOrganizationResponse(organization organizations.Organization) organizationResponse {
	return organizationResponse{
		ID:           string(organization.ID),
		Name:         organization.Name,
		TimeZone:     organization.TimeZone,
		ContactEmail: string(organization.ContactEmail),
		Status:       string(organization.Status),
		CreatedAt:    organization.CreatedAt,
	}
}

func (a *api) platformAuditRecords(w http.ResponseWriter, r *http.Request) {
	session, ok := a.authenticateRequest(w, r)
	if !ok {
		return
	}
	records, err := a.organizations.PlatformAuditRecords(r.Context(), session.UserID)
	if err != nil {
		a.writeFailure(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toAuditRecordsResponse(records))
}

func toAuditRecordsResponse(records []audit.Record) auditRecordsResponse {
	response := auditRecordsResponse{AuditRecords: make([]auditRecordResponse, 0, len(records))}
	for _, record := range records {
		response.AuditRecords = append(response.AuditRecords, auditRecordResponse{
			ID:             record.ID,
			ActorID:        string(record.Actor),
			Action:         string(record.Action),
			OrganizationID: record.OrganizationID,
			MeetingID:      record.MeetingID,
			ChangedFields:  audit.FieldNames(record.ChangedFields),
			OccurredAt:     record.OccurredAt,
		})
	}
	return response
}

func (a *api) changeOrganizationStatus(w http.ResponseWriter, r *http.Request) {
	session, ok := a.authenticateRequest(w, r)
	if !ok {
		return
	}
	var request membershipStatusRequest
	if !decodeStrict(w, r, &request) {
		return
	}
	status, err := a.organizations.ChangeStatus(r.Context(), session.UserID, pathOrganizationID(r), request.Status)
	if err != nil {
		a.writeFailure(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, departmentResponse{ID: r.PathValue(pathOrganization), Status: string(status)})
}
