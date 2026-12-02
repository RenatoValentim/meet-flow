package organizations_test

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

func TestComponentCreateRecordsWhoDidWhatAndWhen(t *testing.T) {
	store := &recordingStore{}

	created, err := newService(stubAdmins{admin: true}, store).Create(context.Background(), "admin-1", validInput())

	if err != nil || len(store.records) != 1 {
		t.Fatalf("error %v, records %d", err, len(store.records))
	}
	record := store.records[0]
	wantTime := time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC)
	if record.Actor != "admin-1" || record.Action != audit.ActionOrganizationCreated ||
		record.OrganizationID != string(created.ID) || !record.OccurredAt.Equal(wantTime) || record.ID == "" {
		t.Errorf("record = %+v", record)
	}
	if created.Status != organizations.StatusPending || !created.CreatedAt.Equal(wantTime) {
		t.Errorf("organization = %+v", created)
	}
	if record.ID == string(created.ID) {
		t.Error("record and organization share an identifier")
	}
}

type exhaustedReader struct{ remaining int }

func (r *exhaustedReader) Read(p []byte) (int, error) {
	if r.remaining <= 0 {
		return 0, errStore
	}
	n := min(len(p), r.remaining)
	r.remaining -= n
	return n, nil
}

func TestComponentCreateReportsAuditIdentifierFailure(t *testing.T) {
	service := organizations.NewService(organizations.Dependencies{
		Clock: fixedClock{}, Randomness: &exhaustedReader{remaining: 16}, Admins: stubAdmins{admin: true},
		Store: &recordingStore{},
	})

	_, err := service.Create(context.Background(), "admin", validInput())

	if !errors.Is(err, errStore) {
		t.Errorf("error = %v", err)
	}
}

func TestComponentPlatformAuditRecordsReturnsTheStoredRecords(t *testing.T) {
	store := &recordingStore{records: []audit.Record{{ID: "one"}}}

	records, err := newService(stubAdmins{admin: true}, store).PlatformAuditRecords(context.Background(), "admin")

	if err != nil || len(records) != 1 || records[0].ID != "one" {
		t.Errorf("records %+v, error %v", records, err)
	}
}

func TestComponentPlatformAuditRecordsRefusesNonAdmins(t *testing.T) {
	store := &recordingStore{records: []audit.Record{{ID: "one"}}}

	records, err := newService(stubAdmins{}, store).PlatformAuditRecords(context.Background(), "someone")

	if !errors.Is(err, organizations.ErrPlatformAdminRequired) || records != nil {
		t.Errorf("records %+v, error %v", records, err)
	}
}

func TestComponentPlatformAuditRecordsReportsInfrastructureFailures(t *testing.T) {
	_, err := newService(stubAdmins{err: errStore}, &recordingStore{}).PlatformAuditRecords(context.Background(), "a")
	if !errors.Is(err, errStore) {
		t.Errorf("admin check error = %v", err)
	}
	_, err = newService(stubAdmins{admin: true}, &recordingStore{err: errStore}).PlatformAuditRecords(context.Background(), "a")
	if !errors.Is(err, errStore) {
		t.Errorf("store error = %v", err)
	}
}

var _ io.Reader = (*exhaustedReader)(nil)
