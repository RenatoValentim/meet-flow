package audiofiles_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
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
	first, second := keyOf(1, 1), keyOf(1, 1)
	sameMeeting := meetings.ChunkKey{Organization: first.Organization, Meeting: first.Meeting, Segment: 2, Number: 5}
	for _, key := range []meetings.ChunkKey{first, sameMeeting, second} {
		if err := store.SaveChunk(context.Background(), key, []byte("sealed")); err != nil {
			t.Fatalf("save: %v", err)
		}
	}
	leftover := filepath.Join(root, string(first.Organization), string(first.Meeting), ".saving-123")
	if err := os.WriteFile(leftover, []byte("half"), 0o600); err != nil {
		t.Fatalf("write leftover: %v", err)
	}

	once := store.DeleteMeeting(context.Background(), first.Organization, first.Meeting)
	twice := store.DeleteMeeting(context.Background(), first.Organization, first.Meeting)
	never := store.DeleteMeeting(context.Background(), first.Organization, meetings.MeetingID(uuid.NewString()))

	files := filesUnder(t, root)
	if once != nil || twice != nil || never != nil || len(files) != 1 || filepath.Base(filepath.Dir(files[0])) != string(second.Meeting) {
		t.Fatalf("errors %v %v %v, files %v", once, twice, never, files)
	}
}

func TestIntegrationDeletingRefusesAnIdentifierTheServerDidNotGenerateAndRemovesNothing(t *testing.T) {
	root := t.TempDir()
	store := audiofiles.New(root)
	key := keyOf(1, 1)
	if err := store.SaveChunk(context.Background(), key, []byte("sealed")); err != nil {
		t.Fatalf("save: %v", err)
	}
	cases := map[string][2]string{
		"empty meeting":          {string(key.Organization), ""},
		"traversal in meeting":   {string(key.Organization), ".."},
		"empty organization":     {"", string(key.Meeting)},
		"separator organization": {string(key.Organization) + "/" + string(key.Meeting), string(key.Meeting)},
		"meeting not canonical":  {string(key.Organization), string(key.Meeting) + "x"},
	}
	for name, ids := range cases {
		err := store.DeleteMeeting(context.Background(), organizations.ID(ids[0]), meetings.MeetingID(ids[1]))
		if !errors.Is(err, audiofiles.ErrInvalidKey) {
			t.Errorf("%s: error %v", name, err)
		}
	}
	if len(filesUnder(t, root)) != 1 {
		t.Fatalf("a refused identifier removed files: %v", filesUnder(t, root))
	}
}

func TestIntegrationAChunkNumberedZeroInSegmentZeroIsSavedAndReadBack(t *testing.T) {
	store := audiofiles.New(t.TempDir())
	key := keyOf(0, 0)

	saveErr := store.SaveChunk(context.Background(), key, []byte("first"))
	read, readErr := store.OpenChunk(context.Background(), key)

	if saveErr != nil || readErr != nil || string(read) != "first" {
		t.Fatalf("save %v, read %q (%v)", saveErr, read, readErr)
	}
}

func TestIntegrationAnIdentifierThatParsesButIsNotCanonicalIsRefused(t *testing.T) {
	valid := keyOf(1, 1)
	upper := meetings.MeetingID(strings.ToUpper(uuid.NewString()))
	braced := meetings.MeetingID("{" + uuid.NewString() + "}")
	for name, meeting := range map[string]meetings.MeetingID{"uppercase": upper, "braced": braced} {
		key := meetings.ChunkKey{Organization: valid.Organization, Meeting: meeting, Segment: 1, Number: 1}
		store := audiofiles.New(t.TempDir())
		if err := store.SaveChunk(context.Background(), key, []byte("x")); !errors.Is(err, audiofiles.ErrInvalidKey) {
			t.Errorf("%s save: %v", name, err)
		}
		if err := store.DeleteMeeting(context.Background(), key.Organization, key.Meeting); !errors.Is(err, audiofiles.ErrInvalidKey) {
			t.Errorf("%s delete: %v", name, err)
		}
	}
}
