package postgres_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

func TestIntegrationAccountStoresReportAnUnavailableDatabase(t *testing.T) {
	store, admin := newStoreWithAdmin(context.Background(), t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	now := time.Now()
	organization := organizations.ID("8f14e45f-ceea-467f-a0e6-9f0f5d6a1b2c")
	member := organizations.Member{User: admin.UserID, Organization: organization, At: now}
	record := audit.Record{ID: "8f14e45f-ceea-467f-a0e6-9f0f5d6a1b2d", Actor: admin.UserID, OccurredAt: now}

	operations := map[string]func() error{
		"create recovery": func() error { return store.CreateRecovery(ctx, hashOf(1), admin.UserID, now) },
		"find recovery":   func() error { _, err := store.FindRecovery(ctx, hashOf(1), now, 5); return err },
		"fail recovery":   func() error { return store.FailRecovery(ctx, hashOf(1)) },
		"stage factor":    func() error { return store.StageRecoveryFactor(ctx, hashOf(1), "h", nil) },
		"complete": func() error {
			_, err := store.CompletePasswordRecovery(ctx, identity.NewPassword{Recovery: hashOf(1)})
			return err
		},
		"admin anywhere":  func() error { _, err := store.IsOrganizationAdminAnywhere(ctx, admin.UserID); return err },
		"admin roles":     func() error { _, err := store.AdminMemberships(ctx, admin.UserID, now); return err },
		"start hold":      func() error { return store.StartHold(ctx, identity.HoldStart{Token: hashOf(1)}) },
		"hold until":      func() error { _, err := store.HoldUntil(ctx, hashOf(1), now); return err },
		"cancel hold":     func() error { return store.CancelHold(ctx, hashOf(1), now, record.ID) },
		"stage pending":   func() error { _, err := store.StagePendingSecret(ctx, admin.UserID, nil); return err },
		"pending":         func() error { _, err := store.PendingSecret(ctx, admin.UserID); return err },
		"confirm pending": func() error { _, err := store.ConfirmPendingSecret(ctx, admin.UserID, 1); return err },
		"find login":      func() error { _, err := store.FindLogin(ctx, admin.Email); return err },
		"actor":           func() error { _, err := store.ActorOf(ctx, member); return err },
		"is admin":        func() error { _, err := store.IsOrganizationAdmin(ctx, member); return err },
		"profile":         func() error { _, err := store.Profile(ctx, member); return err },
		"leave admin": func() error {
			_, err := store.LeaveAdmin(ctx, directory.Departure{Organization: organization})
			return err
		},
		"find appointment": func() error { _, err := store.FindAppointment(ctx, hashOf(1), now); return err },
		"create appointment": func() error {
			_, err := store.CreateAppointment(ctx, directory.Appointment{Organization: organization}, now)
			return err
		},
		"confirm appointment": func() error {
			_, err := store.ConfirmAppointment(ctx, hashOf(1), now, directory.NewInvitation{}, record)
			return err
		},
		"contact change": func() error {
			_, err := store.ScheduleContactChange(ctx, directory.ContactChange{Organization: organization}, now)
			return err
		},
		"organization status": func() error {
			return store.MoveOrganizationStatus(ctx, organization, organizations.StatusActive, organizations.StatusSuspended, record)
		},
		"department status": func() error {
			return store.SetDepartmentStatus(ctx, organizations.Department{Organization: organization}, now, record)
		},
		"membership status": func() error {
			return store.SetMembershipStatus(ctx, organization, "m", directory.MembershipEnded, nil, record)
		},
		"end date":       func() error { return store.SetMembershipEndDate(ctx, organization, "m", nil, record) },
		"role":           func() error { return store.SetOrganizationRole(ctx, organization, "m", "", record) },
		"audit records":  func() error { _, err := store.OrganizationAuditRecords(ctx, organization); return err },
		"people":         func() error { _, err := store.DepartmentPeople(ctx, organization, "d"); return err },
		"manager notice": func() error { _, err := store.ManagerNotice(ctx, organization, "d"); return err },
		"remove":         func() error { return store.RemoveAssignment(ctx, organization, directory.Assignment{}, record) },
		"assignment role": func() error {
			_, err := store.AssignmentRole(ctx, organization, "d", "m")
			return err
		},
		"platform invitation": func() error {
			return store.CreatePlatformAdminInvitation(ctx, identity.PlatformAdminInvitation{Email: "a@example.com"})
		},
		"find platform invitation": func() error { _, err := store.FindPlatformAdminInvitation(ctx, hashOf(1), now); return err },
		"stage platform admin":     func() error { return store.StagePlatformAdmin(ctx, hashOf(1), "h", nil) },
		"accept platform admin":    func() error { _, err := store.AcceptPlatformAdmin(ctx, hashOf(1), now, 1, record.ID); return err },
		"platform admins":          func() error { _, err := store.PlatformAdmins(ctx); return err },
		"authorize recovery": func() error {
			_, err := store.AuthorizePlatformRecovery(ctx, admin.UserID, admin.UserID, now, record.ID, now)
			return err
		},
		"platform standing": func() error { _, _, err := store.PlatformRecoveryStanding(ctx, admin.UserID, now); return err },
		"user block":        func() error { return store.SetUserBlock(ctx, identity.UserBlock{Email: "a@example.com"}) },
		"save assignment": func() error {
			_, err := store.SaveAssignment(ctx, organization, directory.Assignment{}, record)
			return err
		},
	}
	for name, operation := range operations {
		err := operation()
		if err == nil || errors.Is(err, identity.ErrNotFound) {
			t.Errorf("%s: error = %v", name, err)
		}
	}
}
