package audiofiles_test

import (
	"context"
	"errors"
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/audiofiles"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
)

func TestIntegrationASavedChunkIsReadBackWholeAndOnlyFromItsOwnKey(t *testing.T) {
	store := audiofiles.New(t.TempDir())
	key := keyOf(2, 7)
	neighbour := meetings.ChunkKey{Organization: key.Organization, Meeting: key.Meeting, Segment: 2, Number: 8}
	if err := store.SaveChunk(context.Background(), key, []byte("sealed bytes")); err != nil {
		t.Fatalf("save: %v", err)
	}

	read, err := store.OpenChunk(context.Background(), key)
	_, missing := store.OpenChunk(context.Background(), neighbour)

	if err != nil || string(read) != "sealed bytes" || missing == nil {
		t.Fatalf("read %q, error %v, neighbour error %v", read, err, missing)
	}
}

func TestIntegrationAKeyThatTheServerDidNotGenerateIsNeverTurnedIntoAPathToRead(t *testing.T) {
	valid := keyOf(1, 1)
	cases := map[string]meetings.ChunkKey{
		"organization with a traversal": {Organization: "../../etc", Meeting: valid.Meeting, Segment: 1, Number: 1},
		"meeting with a separator":      {Organization: valid.Organization, Meeting: "a/b", Segment: 1, Number: 1},
		"negative segment":              {Organization: valid.Organization, Meeting: valid.Meeting, Segment: -1, Number: 1},
		"negative number":               {Organization: valid.Organization, Meeting: valid.Meeting, Segment: 1, Number: -1},
	}
	for name, key := range cases {
		_, err := audiofiles.New(t.TempDir()).OpenChunk(context.Background(), key)
		if !errors.Is(err, audiofiles.ErrInvalidKey) {
			t.Errorf("%s: error %v", name, err)
		}
	}
}
