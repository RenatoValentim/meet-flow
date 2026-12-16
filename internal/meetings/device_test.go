package meetings_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
)

func TestComponentStartingRecordingReturnsTheDeviceSecretOnceAndKeepsOnlyItsHash(t *testing.T) {
	store, stored := storedMeeting("organizer")

	confirmed, err := newService(organizerIn(directory.RoleCollaborator), store).Start(context.Background(), actingMember(),
		organization, string(stored.ID), meetings.StartInput{Notice: uuid.NewString()})

	if err != nil || len(store.started) != 1 {
		t.Fatalf("error %v, started %+v", err, store.started)
	}
	if len(confirmed.DeviceSecret) < 43 || meetings.HashDeviceSecret(confirmed.DeviceSecret) != store.started[0].DeviceSecretHash {
		t.Fatalf("secret %q does not match the stored hash", confirmed.DeviceSecret)
	}
}

func TestComponentEveryStartGetsADifferentDeviceSecret(t *testing.T) {
	secrets := map[string]bool{}
	for range 3 {
		store, stored := storedMeeting("organizer")
		confirmed, err := newService(organizerIn(directory.RoleCollaborator), store).Start(context.Background(), actingMember(),
			organization, string(stored.ID), meetings.StartInput{Notice: uuid.NewString()})
		if err != nil {
			t.Fatalf("start: %v", err)
		}
		secrets[confirmed.DeviceSecret] = true
	}
	if len(secrets) != 3 {
		t.Fatalf("secrets repeat: %v", secrets)
	}
}
