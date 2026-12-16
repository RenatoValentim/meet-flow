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
