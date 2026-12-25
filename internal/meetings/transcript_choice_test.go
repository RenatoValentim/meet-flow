package meetings_test

import (
	"context"
	"errors"
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
)

func TestOnlyTheThreeTranscriptChoicesAreAccepted(t *testing.T) {
	for raw, want := range map[string]meetings.TranscriptChoice{
		"": meetings.TranscriptUndecided, "keep": meetings.TranscriptKept, "erase": meetings.TranscriptErased,
	} {
		if got, err := meetings.ParseTranscriptChoice(raw); err != nil || got != want {
			t.Errorf("%q: %q (%v)", raw, got, err)
		}
	}
	for _, raw := range []string{"Keep", " erase", "delete"} {
		if _, err := meetings.ParseTranscriptChoice(raw); !errors.Is(err, meetings.ErrInvalidTranscriptChoice) {
			t.Errorf("%q: %v", raw, err)
		}
	}
}

func TestComponentTheChoiceAboutTheTranscriptReachesTheStoreAndTheAuditRecordNamesIt(t *testing.T) {
	for choice, want := range map[meetings.TranscriptChoice]audit.Action{
		meetings.TranscriptUndecided: audit.ActionAudioDiscarded,
		meetings.TranscriptKept:      audit.ActionAudioDiscardedTranscriptKept,
		meetings.TranscriptErased:    audit.ActionAudioAndTranscriptDiscarded,
	} {
		service, discarding, _, stored := newDiscardService(organizerIn(directory.RoleCollaborator), meetings.StatusRecorded)

		if _, err := service.DiscardAudio(context.Background(), actingMember(), organization, string(stored.ID), choice); err != nil {
			t.Fatalf("%q: %v", choice, err)
		}

		if got := discarding.discarded[0]; got.Transcript != choice || got.Record.Action != want {
			t.Errorf("%q: stored %q with action %q, want %q", choice, got.Transcript, got.Record.Action, want)
		}
	}
}

func TestComponentOnlyWhoMayDiscardTheAudioNowIsToldSo(t *testing.T) {
	for name, c := range map[string]struct {
		actors fakeActors
		status meetings.Status
		audio  meetings.AudioState
		want   bool
	}{
		"organizer":              {organizerIn(directory.RoleCollaborator), meetings.StatusRecorded, meetings.AudioAvailable, true},
		"organizer, uploading":   {organizerIn(directory.RoleCollaborator), meetings.StatusUploading, "", true},
		"organizer, recording":   {organizerIn(directory.RoleCollaborator), meetings.StatusRecording, "", false},
		"organizer, expired":     {organizerIn(directory.RoleCollaborator), meetings.StatusRecorded, meetings.AudioExpired, false},
		"organizer, discarded":   {organizerIn(directory.RoleCollaborator), meetings.StatusRecorded, meetings.AudioDiscarded, false},
		"organizer, only reader": {organizerIn(directory.RoleDepartmentReader), meetings.StatusRecorded, meetings.AudioAvailable, false},
		"manager":                {manager(), meetings.StatusRecorded, meetings.AudioAvailable, false},
	} {
		service, discarding, _, stored := newDiscardService(c.actors, c.status)
		stored.AudioState = c.audio
		discarding.store.stored[stored.ID] = stored

		found, err := service.Read(context.Background(), actingMember(), organization, string(stored.ID))

		if err != nil || found.CanDiscardAudio != c.want {
			t.Errorf("%s: %v (%v), want %v", name, found.CanDiscardAudio, err, c.want)
		}
	}
}
