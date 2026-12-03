package postgres_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
	"github.com/RenatoValentim/meet-flow/internal/postgres"
)

const selectMeetingRecords = `SELECT action, actor_user_id::text, organization_id::text, occurred_at,
	meeting_id::text, COALESCE(array_to_string(changed_fields, ','), '') FROM audit_records WHERE meeting_id = $1`

func meetingRecordFor(owner tenant, meeting meetings.NewMeeting, action audit.Action, fields ...audit.ChangedField) audit.Record {
	return audit.Record{
		ID: uuid.NewString(), Actor: identity.UserID(owner.user), Action: action, OrganizationID: owner.organization,
		OccurredAt: storeNow().Add(time.Hour), MeetingID: string(meeting.ID), ChangedFields: fields,
	}
}

func updateOfMeeting(owner tenant, meeting meetings.NewMeeting) meetings.MeetingUpdate {
	moved := meeting.ScheduledAt.Add(24 * time.Hour)
	return meetings.MeetingUpdate{
		Organization: meeting.Organization, ID: meeting.ID, Title: "Retro", Agenda: "Wins", ScheduledAt: &moved,
		Record: meetingRecordFor(owner, meeting, audit.ActionMeetingChanged, "title", "agenda", "scheduled_at"),
	}
}

func createdMeeting(ctx context.Context, t *testing.T, f isolationFixture) (*postgres.Store, meetings.NewMeeting) {
	t.Helper()
	store := postgres.NewStore(f.database.restricted)
	meeting := newMeetingFor(f.first)
	if _, err := store.CreateMeeting(ctx, meeting); err != nil {
		t.Fatalf("create: %v", err)
	}
	return store, meeting
}

func TestIntegrationAnUpdateChangesTheMeetingAndStoresItsAuditRecordWithoutContent(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)
	store, meeting := createdMeeting(ctx, t, f)
	update := updateOfMeeting(f.first, meeting)

	changed, err := store.UpdateMeeting(ctx, update)

	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if changed.Title != "Retro" || changed.Agenda != "Wins" || !changed.ScheduledAt.Equal(*update.ScheduledAt) ||
		changed.Status != meetings.StatusScheduled {
		t.Fatalf("changed %+v", changed)
	}
	var action, actor, organization, meetingID, fields string
	var at time.Time
	err = f.database.owner.QueryRow(ctx, selectMeetingRecords, string(meeting.ID)).Scan(&action, &actor, &organization, &at, &meetingID, &fields)
	if err != nil {
		t.Fatalf("record: %v", err)
	}
	if action != "meeting_changed" || actor != f.first.user || organization != f.first.organization ||
		!at.Equal(update.Record.OccurredAt) || fields != "title,agenda,scheduled_at" || strings.Contains(fields, "Retro") {
		t.Fatalf("record %s %s %s %v %s", action, actor, organization, at, fields)
	}
}

func TestIntegrationAnUpdateCanClearTheScheduledTime(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)
	store, meeting := createdMeeting(ctx, t, f)
	update := updateOfMeeting(f.first, meeting)
	update.ScheduledAt = nil

	changed, err := store.UpdateMeeting(ctx, update)

	if err != nil || changed.ScheduledAt != nil {
		t.Fatalf("changed %+v, error %v", changed, err)
	}
}

func TestIntegrationCancellingKeepsTheMeetingReadableAndStoresAnAuditRecordWithoutFields(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)
	store, meeting := createdMeeting(ctx, t, f)
	record := meetingRecordFor(f.first, meeting, audit.ActionMeetingCancelled)

	cancelled, err := store.CancelMeeting(ctx, meetings.MeetingCancellation{Organization: meeting.Organization, ID: meeting.ID, Record: record})

	if err != nil || cancelled.Status != meetings.StatusCancelled || cancelled.Title != "Planning" {
		t.Fatalf("cancelled %+v, error %v", cancelled, err)
	}
	found, err := store.FindMeeting(ctx, meeting.Organization, meeting.ID)
	if err != nil || found.Status != meetings.StatusCancelled {
		t.Fatalf("found %+v, error %v", found, err)
	}
	var action, actor, organization, meetingID, fields string
	var at time.Time
	err = f.database.owner.QueryRow(ctx, selectMeetingRecords, string(meeting.ID)).Scan(&action, &actor, &organization, &at, &meetingID, &fields)
	if err != nil || action != "meeting_cancelled" || actor != f.first.user || !at.Equal(record.OccurredAt) || fields != "" {
		t.Fatalf("record %s %s %v %q, error %v", action, actor, at, fields, err)
	}
}

func TestIntegrationACancelledMeetingRefusesEveryChangeAndLeavesNoRecord(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)
	store, meeting := createdMeeting(ctx, t, f)
	cancellation := meetings.MeetingCancellation{Organization: meeting.Organization, ID: meeting.ID,
		Record: meetingRecordFor(f.first, meeting, audit.ActionMeetingCancelled)}
	if _, err := store.CancelMeeting(ctx, cancellation); err != nil {
		t.Fatalf("cancel: %v", err)
	}

	_, updateErr := store.UpdateMeeting(ctx, updateOfMeeting(f.first, meeting))
	cancellation.Record.ID = uuid.NewString()
	_, cancelErr := store.CancelMeeting(ctx, cancellation)

	if !errors.Is(updateErr, meetings.ErrMeetingCancelled) || !errors.Is(cancelErr, meetings.ErrMeetingCancelled) {
		t.Fatalf("errors %v, %v", updateErr, cancelErr)
	}
	var count int
	if err := f.database.owner.QueryRow(ctx, `SELECT count(*) FROM audit_records WHERE meeting_id = $1`, string(meeting.ID)).Scan(&count); err != nil || count != 1 {
		t.Fatalf("%d records, error %v; only the cancellation may be recorded", count, err)
	}
	found, _ := store.FindMeeting(ctx, meeting.Organization, meeting.ID)
	if found.Title != "Planning" {
		t.Fatalf("title %q changed after cancellation", found.Title)
	}
}

func TestIntegrationAnotherOrganizationCannotChangeOrCancelAMeeting(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)
	store, meeting := createdMeeting(ctx, t, f)
	update := updateOfMeeting(f.second, meeting)
	update.Organization = organizations.ID(f.second.organization)
	cancellation := meetings.MeetingCancellation{Organization: update.Organization, ID: meeting.ID,
		Record: meetingRecordFor(f.second, meeting, audit.ActionMeetingCancelled)}

	_, updateErr := store.UpdateMeeting(ctx, update)
	_, cancelErr := store.CancelMeeting(ctx, cancellation)

	if !errors.Is(updateErr, meetings.ErrMeetingNotFound) || !errors.Is(cancelErr, meetings.ErrMeetingNotFound) {
		t.Fatalf("errors %v, %v", updateErr, cancelErr)
	}
	found, _ := store.FindMeeting(ctx, meeting.Organization, meeting.ID)
	if found.Title != "Planning" || found.Status != meetings.StatusScheduled {
		t.Fatalf("meeting %+v changed by another Organization", found)
	}
}
