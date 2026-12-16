package audiofiles_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"

	"github.com/RenatoValentim/meet-flow/internal/audiofiles"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

func keyOf(segment, number int) meetings.ChunkKey {
	return meetings.ChunkKey{
		Organization: organizations.ID(uuid.NewString()), Meeting: meetings.MeetingID(uuid.NewString()), Segment: segment, Number: number,
	}
}

func filesUnder(t *testing.T, root string) []string {
	t.Helper()
	var found []string
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			found = append(found, path)
		}
		return err
	})
	if err != nil {
		t.Fatalf("walk: %v", err)
	}
	return found
}

func TestIntegrationASavedChunkIsReadableByTheOwnerOnlyAndLivesUnderTheRoot(t *testing.T) {
	root := t.TempDir()
	key := keyOf(2, 7)

	err := audiofiles.New(root).SaveChunk(context.Background(), key, []byte("sealed bytes"))

	files := filesUnder(t, root)
	if err != nil || len(files) != 1 {
		t.Fatalf("error %v, files %v", err, files)
	}
	content, readErr := os.ReadFile(files[0])
	info, statErr := os.Stat(files[0])
	if readErr != nil || statErr != nil || string(content) != "sealed bytes" || info.Mode().Perm() != 0o600 {
		t.Fatalf("content %q (%v), mode %v (%v)", content, readErr, info.Mode(), statErr)
	}
	relative, _ := filepath.Rel(root, files[0])
	if filepath.Dir(filepath.Dir(relative)) != string(key.Organization) {
		t.Fatalf("path %s is not under the Organization", relative)
	}
}

func TestIntegrationSavingTheSameKeyAgainReplacesTheChunkWholeAndLeavesNoTemporaryFile(t *testing.T) {
	root := t.TempDir()
	key := keyOf(1, 1)
	store := audiofiles.New(root)

	first := store.SaveChunk(context.Background(), key, []byte("first value, longer"))
	second := store.SaveChunk(context.Background(), key, []byte("second"))

	files := filesUnder(t, root)
	if first != nil || second != nil || len(files) != 1 {
		t.Fatalf("errors %v, %v, files %v", first, second, files)
	}
	if content, _ := os.ReadFile(files[0]); string(content) != "second" {
		t.Fatalf("content %q", content)
	}
}

func TestIntegrationAKeyThatTheServerDidNotGenerateIsRefusedAndWritesNothing(t *testing.T) {
	root := filepath.Join(t.TempDir(), "audio")
	valid := keyOf(1, 1)
	cases := map[string]meetings.ChunkKey{
		"organization with a traversal": {Organization: "../../etc", Meeting: valid.Meeting, Segment: 1, Number: 1},
		"meeting with a separator":      {Organization: valid.Organization, Meeting: "a/b", Segment: 1, Number: 1},
		"meeting that is not canonical": {Organization: valid.Organization, Meeting: meetings.MeetingID(uuid.NewString() + "x"), Segment: 1, Number: 1},
		"empty meeting":                 {Organization: valid.Organization, Segment: 1, Number: 1},
		"negative segment":              {Organization: valid.Organization, Meeting: valid.Meeting, Segment: -1, Number: 1},
		"negative number":               {Organization: valid.Organization, Meeting: valid.Meeting, Segment: 1, Number: -1},
	}
	for name, key := range cases {
		err := audiofiles.New(root).SaveChunk(context.Background(), key, []byte("x"))
		if !errors.Is(err, audiofiles.ErrInvalidKey) {
			t.Errorf("%s: error %v", name, err)
		}
	}
	if _, err := os.Stat(root); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a refused key created %s: %v", root, err)
	}
}

func TestIntegrationDeletingAMeetingRemovesEveryFileOfThatMeetingOnlyAndCanBeRepeated(t *testing.T) {
	root := t.TempDir()
	store := audiofiles.New(root)
	target := keyOf(1, 1)
	sameOrganization := meetings.ChunkKey{Organization: target.Organization, Meeting: meetings.MeetingID(uuid.NewString()), Segment: 1, Number: 1}
	for _, key := range []meetings.ChunkKey{target, {Organization: target.Organization, Meeting: target.Meeting, Segment: 2, Number: 3}, sameOrganization, keyOf(1, 1)} {
		if err := store.SaveChunk(context.Background(), key, []byte("sealed")); err != nil {
			t.Fatalf("save: %v", err)
		}
	}
	leftover := filepath.Join(root, string(target.Organization), string(target.Meeting), ".saving-123")
	if err := os.WriteFile(leftover, []byte("half"), 0o600); err != nil {
		t.Fatalf("write leftover: %v", err)
	}

	first := store.DeleteMeetingAudio(context.Background(), target.Organization, target.Meeting)
	second := store.DeleteMeetingAudio(context.Background(), target.Organization, target.Meeting)

	if first != nil || second != nil || len(filesUnder(t, root)) != 2 {
		t.Fatalf("errors %v, %v, files left %v", first, second, filesUnder(t, root))
	}
}

func TestIntegrationDeletingNeverReachesOutsideTheMeetingFolder(t *testing.T) {
	root := filepath.Join(t.TempDir(), "audio")
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatalf("make root: %v", err)
	}
	valid := keyOf(1, 1)
	cases := map[string]meetings.ChunkKey{
		"organization with a traversal": {Organization: "..", Meeting: valid.Meeting},
		"meeting with a traversal":      {Organization: valid.Organization, Meeting: ".."},
		"empty meeting":                 {Organization: valid.Organization},
		"empty organization":            {Meeting: valid.Meeting},
		"not canonical":                 {Organization: valid.Organization, Meeting: meetings.MeetingID(uuid.NewString() + "x")},
	}
	for name, key := range cases {
		err := audiofiles.New(root).DeleteMeetingAudio(context.Background(), key.Organization, key.Meeting)
		if !errors.Is(err, audiofiles.ErrInvalidKey) {
			t.Errorf("%s: error %v", name, err)
		}
	}
	if _, err := os.Stat(root); err != nil {
		t.Fatalf("root is gone: %v", err)
	}
}
