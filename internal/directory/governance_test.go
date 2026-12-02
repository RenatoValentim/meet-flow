package directory_test

import (
	"context"
	"crypto/rand"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

type fakeGovernance struct {
	departure   directory.Departure
	vacancy     directory.Vacancy
	appointment directory.Appointment
	view        directory.AppointmentView
	change      directory.ContactChange
	invitation  directory.NewInvitation
	err         error
	vacancies   []directory.VacancyMessage
	confirms    []directory.AppointmentMessage
	contacts    []directory.ContactChangeMessage
}

func (f *fakeGovernance) LeaveAdmin(_ context.Context, departure directory.Departure) (directory.Vacancy, error) {
	f.departure = departure
	return f.vacancy, f.err
}

func (f *fakeGovernance) CreateAppointment(_ context.Context, appointment directory.Appointment, _ time.Time) (directory.AppointmentView, error) {
	f.appointment = appointment
	return f.view, f.err
}

func (f *fakeGovernance) FindAppointment(context.Context, identity.TokenHash, time.Time) (directory.AppointmentView, error) {
	return f.view, f.err
}

func (f *fakeGovernance) ConfirmAppointment(
	_ context.Context, _ identity.TokenHash, _ time.Time, invitation directory.NewInvitation, _ audit.Record,
) (identity.Email, error) {
	f.invitation = invitation
	return "nova@example.com", f.err
}

func (f *fakeGovernance) ScheduleContactChange(_ context.Context, change directory.ContactChange, _ time.Time) (directory.AppointmentView, error) {
	f.change = change
	return f.view, f.err
}

func (f *fakeGovernance) SendVacancyNotice(_ context.Context, message directory.VacancyMessage) error {
	f.vacancies = append(f.vacancies, message)
	return nil
}

func (f *fakeGovernance) SendAppointmentConfirmation(_ context.Context, message directory.AppointmentMessage) error {
	f.confirms = append(f.confirms, message)
	return nil
}

func (f *fakeGovernance) SendContactChange(_ context.Context, message directory.ContactChangeMessage) error {
	f.contacts = append(f.contacts, message)
	return nil
}

func governanceService(t *testing.T, governance *fakeGovernance) (*fixture, *directory.Service) {
	t.Helper()
	f := newFixture(t)
	dependencies := f.dependenciesWith(rand.Reader)
	dependencies.Governance, dependencies.Notices = governance, governance
	return f, directory.NewService(dependencies)
}

func TestComponentTheLastAdminLeavingAnnouncesTheVacancy(t *testing.T) {
	governance := &fakeGovernance{vacancy: directory.Vacancy{Organization: "Prefeitura", Recipients: []identity.Email{"c@example.com", "n@example.com"}}}
	_, service := governanceService(t, governance)

	if err := service.LeaveAdmin(context.Background(), organizationAdmin(), activeOrganization, ""); err != nil {
		t.Fatalf("leave: %v", err)
	}
	if governance.departure.Successor != "" || governance.departure.Left.Action != audit.ActionOrganizationAdminLeft || len(governance.vacancies) != 2 {
		t.Fatalf("departure %+v, notices %+v", governance.departure, governance.vacancies)
	}
}

func TestComponentASuccessorNeedsARecentSecondFactor(t *testing.T) {
	governance := &fakeGovernance{}
	f, service := governanceService(t, governance)
	member := organizationAdmin()

	if err := service.LeaveAdmin(context.Background(), member, activeOrganization, someMembership); !errors.Is(err, directory.ErrRecentSecondFactorRequired) {
		t.Fatalf("stale: %v", err)
	}
	member.SecondFactorAt = f.clock.Now().Add(-15 * time.Minute)
	if err := service.LeaveAdmin(context.Background(), member, activeOrganization, someMembership); err != nil || governance.departure.Successor != someMembership {
		t.Fatalf("with successor: %v", err)
	}
	for name, c := range map[string]struct {
		member organizations.Member
		id     organizations.ID
		raw    string
		want   error
	}{
		"no active":           {organizations.Member{User: "u"}, activeOrganization, "", organizations.ErrActiveOrganizationRequired},
		"other":               {member, "other", "", organizations.ErrNotFound},
		"bad successor":       {member, activeOrganization, "x", directory.ErrMembershipNotFound},
		"uppercase successor": {member, activeOrganization, strings.ToUpper(someMembership), directory.ErrMembershipNotFound},
	} {
		if err := service.LeaveAdmin(context.Background(), c.member, c.id, c.raw); !errors.Is(err, c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestComponentAnAppointmentWaitsForTheContact(t *testing.T) {
	governance := &fakeGovernance{view: directory.AppointmentView{Organization: "Prefeitura", Contact: "c@example.com", Email: "nova@example.com"}}
	f, service := governanceService(t, governance)

	if err := service.RequestAppointment(context.Background(), platformAdmin, testOrganization, "Nova@Example.com"); err != nil {
		t.Fatalf("request: %v", err)
	}
	confirm := governance.confirms[0]
	if confirm.To != "c@example.com" || confirm.Appointee != "nova@example.com" || len(f.mailer.invitations) != 0 ||
		!strings.HasPrefix(confirm.Link, testBaseURL+"/admin-appointments/") {
		t.Fatalf("confirm %+v, invitations %d", confirm, len(f.mailer.invitations))
	}
	token := tokenOf(confirm.Link)
	if view, err := service.ViewAppointment(context.Background(), token); err != nil || view.Email != "nova@example.com" {
		t.Fatalf("view: %+v, %v", view, err)
	}
	if err := service.ConfirmAppointment(context.Background(), token); err != nil || !governance.invitation.Appointment ||
		len(f.mailer.invitations) != 1 || f.mailer.invitations[0].To != "nova@example.com" {
		t.Fatalf("confirm: %v, %+v", err, governance.invitation)
	}
	governance.err = identity.ErrNotFound
	if err := service.ConfirmAppointment(context.Background(), token); !errors.Is(err, directory.ErrAppointmentUnavailable) {
		t.Fatalf("confirm unusable: %v", err)
	}
	if _, err := service.ViewAppointment(context.Background(), "bad"); !errors.Is(err, directory.ErrAppointmentUnavailable) {
		t.Fatalf("view bad: %v", err)
	}
}

func TestComponentAContactChangeTellsTheCurrentContact(t *testing.T) {
	governance := &fakeGovernance{view: directory.AppointmentView{Organization: "Prefeitura", Contact: "c@example.com"}}
	f, service := governanceService(t, governance)

	if err := service.ChangeContact(context.Background(), platformAdmin, testOrganization, "novo@example.com"); err != nil {
		t.Fatalf("change: %v", err)
	}
	if !governance.change.EffectiveAt.Equal(f.clock.Now().Add(72*time.Hour)) || len(governance.contacts) != 1 ||
		governance.contacts[0].To != "c@example.com" || governance.contacts[0].NewContact != "novo@example.com" {
		t.Fatalf("change %+v, notices %+v", governance.change, governance.contacts)
	}
	if err := service.ChangeContact(context.Background(), "someone", testOrganization, "novo@example.com"); !errors.Is(err, organizations.ErrPlatformAdminRequired) {
		t.Fatalf("not a platform admin: %v", err)
	}
	if err := service.ChangeContact(context.Background(), platformAdmin, "x", "novo@example.com"); !errors.Is(err, organizations.ErrNotFound) {
		t.Fatalf("bad organization: %v", err)
	}
}

func tokenOf(link string) string {
	return link[strings.LastIndex(link, "/")+1:]
}

func TestComponentAnAppointmentNeedsACanonicalOrganizationIdentifier(t *testing.T) {
	governance := &fakeGovernance{}
	_, service := governanceService(t, governance)

	err := service.RequestAppointment(context.Background(), platformAdmin, organizations.ID(strings.ToUpper(string(testOrganization))), "nova@example.com")

	if !errors.Is(err, organizations.ErrNotFound) || len(governance.confirms) != 0 {
		t.Fatalf("error %v, confirms %d", err, len(governance.confirms))
	}
}
