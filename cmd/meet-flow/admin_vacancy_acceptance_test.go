package main

import (
	"net/http"
	"testing"
	"time"
)

const (
	appointee      = "nova.admin@exemplo.example"
	contactChange  = 72 * time.Hour
	newContact     = "novo.contato@exemplo.example"
	vacancyMessage = "/admin-departure"
)

func (m *member) leaveAdmin(session, successor string) apiResponse {
	body := `{}`
	if successor != "" {
		body = `{"successor_membership_id":"` + successor + `"}`
	}
	return m.h.request(http.MethodPost, organizationURL+m.organization+vacancyMessage, session, body)
}

func (m *member) requestAppointment(email string) apiResponse {
	return m.h.request(http.MethodPost, organizationURL+m.organization+"/admin-appointments", m.platform, `{"email":"`+email+`"}`)
}

func TestAcceptanceAnAdminLeavesWithASuccessor(t *testing.T) {
	s := newDepartmentSetting(t)
	m := s.m

	if res := m.leaveAdmin(s.admin, s.manager.membership); res.status != http.StatusNoContent {
		t.Fatalf("leave: %d %s", res.status, res.body)
	}

	if res := m.departments(http.MethodPost, s.admin, "", `{"name":"Obras"}`); res.status != http.StatusForbidden {
		t.Fatalf("the former admin kept admin powers: %d", res.status)
	}
	if res := m.setStatus(s.manager.session, s.collaborator.membership, "suspended"); res.status != http.StatusOK {
		t.Fatalf("the successor has no admin powers: %d %s", res.status, res.body)
	}
	if len(m.h.mail.vacancyNotices()) != 0 {
		t.Fatal("a vacancy was announced although a successor took over")
	}
	if m.adminAuditCount(t, "organization_admin_left") != 1 {
		t.Fatal("leaving left no Audit Record")
	}
}

func TestAcceptanceTheLastAdminLeavingOpensAnAdminVacancyAndWorkContinues(t *testing.T) {
	s := newDepartmentSetting(t)
	m := s.m

	if res := m.leaveAdmin(s.admin, ""); res.status != http.StatusNoContent {
		t.Fatalf("leave: %d %s", res.status, res.body)
	}

	recipients := map[string]bool{}
	for _, notice := range m.h.mail.vacancyNotices() {
		recipients[string(notice.To)] = notice.Organization == "Prefeitura de Exemplo"
	}
	if !recipients[contactMail] || !recipients["first.admin@nicfilms.example"] || len(recipients) != 2 {
		t.Fatalf("vacancy notices to %v", recipients)
	}
	if status := m.profileStatus(s.collaborator.session); status != http.StatusOK {
		t.Fatalf("work stopped during the vacancy: %d", status)
	}
	if res := m.inviteTo(s.manager.session, s.health, "nova@exemplo.example", "collaborator"); res.status != http.StatusCreated {
		t.Fatalf("a manager stopped staffing during the vacancy: %d %s", res.status, res.body)
	}
}

func TestAcceptanceANewAdminIsAppointedOnlyAfterTheContactConfirms(t *testing.T) {
	s := newDepartmentSetting(t)
	m := s.m
	m.leaveAdmin(s.admin, "")

	if res := m.h.request(http.MethodPost, organizationURL+m.organization+"/admin-appointments", s.admin, `{"email":"`+appointee+`"}`); res.status != http.StatusForbidden {
		t.Fatalf("a member requested an appointment: %d %s", res.status, res.body)
	}
	if res := m.requestAppointment("first.admin@nicfilms.example"); res.status != http.StatusConflict {
		t.Fatalf("a Platform Admin was appointed: %d %s", res.status, res.body)
	}
	invitationsBefore := m.h.mail.invitationCount()
	if res := m.requestAppointment(appointee); res.status != http.StatusAccepted {
		t.Fatalf("request: %d %s", res.status, res.body)
	}
	confirmation := m.h.mail.lastAppointment()
	if confirmation.To != contactMail || m.h.mail.invitationCount() != invitationsBefore {
		t.Fatalf("confirmation %+v, invitations before confirming %d", confirmation, m.h.mail.invitationCount()-invitationsBefore)
	}
	token := tokenFromLink(confirmation.Link)
	if res := m.h.request(http.MethodGet, "/admin-appointments/"+token, "", ""); res.status != http.StatusOK || res.field(t, "email") != appointee {
		t.Fatalf("view: %d %s", res.status, res.body)
	}
	if res := m.h.request(http.MethodPost, "/admin-appointments/"+token+"/confirmation", "", ""); res.status != http.StatusNoContent {
		t.Fatalf("confirm: %d %s", res.status, res.body)
	}

	invitation := m.h.mail.lastInvitation()
	if invitation.To != appointee {
		t.Fatalf("invitation %+v", invitation)
	}
	o := &onboarding{h: m.h, organization: m.organization}
	invited := tokenFromLink(invitation.Link)
	proof := o.confirmEmail(t, invited)
	secret := o.setUpAccount(t, invited, proof)
	if res := m.h.request(http.MethodPost, "/invitations/"+invited+"/acceptance", proof, codeBody(m.h.code(secret))); res.status != http.StatusCreated {
		t.Fatalf("accept: %d %s", res.status, res.body)
	}
	if res := m.h.request(http.MethodPost, "/admin-appointments/"+token+"/confirmation", "", ""); res.status != http.StatusGone {
		t.Fatalf("confirm twice: %d %s", res.status, res.body)
	}
}

func TestAcceptanceAContactChangeTakesEffectAfterThreeDays(t *testing.T) {
	m := newMember(t)

	res := m.h.request(http.MethodPut, organizationURL+m.organization+"/contact", m.platform, `{"email":"`+newContact+`"}`)
	if res.status != http.StatusAccepted {
		t.Fatalf("change contact: %d %s", res.status, res.body)
	}
	if notices := m.h.mail.contactChanges(); len(notices) != 1 || notices[0].To != contactMail {
		t.Fatalf("the previous contact was not told: %+v", notices)
	}
	m.requestAppointment(appointee)
	if got := m.h.mail.lastAppointment().To; got != contactMail {
		t.Fatalf("before 72 hours the confirmation went to %s", got)
	}
	m.h.clock.advance(contactChange)
	m.platform = m.h.logIn(m.platformSecret)
	m.requestAppointment(appointee)
	if got := m.h.mail.lastAppointment().To; got != newContact {
		t.Fatalf("after 72 hours the confirmation went to %s", got)
	}
}
