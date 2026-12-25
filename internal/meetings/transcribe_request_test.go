package meetings_test

import (
	"context"
	"crypto/rand"
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
)

func TestComponentEveryWayToCompleteARecordingSaysWhetherItIsTranscribed(t *testing.T) {
	for _, wanted := range []bool{true, false} {
		sending := newAudioSetting(t, meetings.StatusRecording, organizerIn(directory.RoleCollaborator))
		sending.service.TranscribeRecordings = wanted
		if _, err := sending.receive(sending.input([]byte("audio"))); err != nil {
			t.Fatalf("receive: %v", err)
		}
		finishing, finished, stored := newFinishService(organizerIn(directory.RoleCollaborator), meetings.StatusRecording)
		finishing.TranscribeRecordings = wanted
		if _, err := finishing.Finish(context.Background(), actingMember(), organization, string(stored.ID), oneSegment()); err != nil {
			t.Fatalf("finish: %v", err)
		}
		stopped := &recordingFinisher{}
		stopping := meetings.NewService(meetings.Dependencies{
			Clock: fakeClock{}, Randomness: rand.Reader, Finishing: stopped, TranscribeRecordings: wanted,
			AutoStops: &fakeAutoStops{overdue: []meetings.OverdueRecording{{Organization: organization, Meeting: "meeting"}}},
		})
		if _, err := stopping.StopOverdue(context.Background()); err != nil {
			t.Fatalf("stop: %v", err)
		}

		if sending.chunks.accepted[0].Transcribe != wanted || finished.finished[0].Transcribe != wanted || stopped.finished[0].Transcribe != wanted {
			t.Errorf("wanted %v: chunk %v, finish %v, automatic stop %v", wanted, sending.chunks.accepted[0].Transcribe,
				finished.finished[0].Transcribe, stopped.finished[0].Transcribe)
		}
	}
}
