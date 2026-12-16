// Package audiofiles keeps sealed audio chunks as files in one directory on the server's disk.
package audiofiles

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/google/uuid"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const (
	directoryMode  os.FileMode = 0o700
	fileExtension              = ".chunk"
	temporaryStart             = ".saving-"
)

// ErrInvalidKey means a chunk key holds an identifier that the platform does not generate, so it is
// never turned into a path.
var ErrInvalidKey = errors.New("invalid chunk key")

// Directory keeps chunks under a root directory, one file per chunk, in a folder per Organization and
// meeting. Every part of a path comes from a validated identifier, never from client input.
type Directory struct {
	root string
}

// New returns a Directory that keeps chunks under root. The root is created on the first save.
func New(root string) *Directory {
	return &Directory{root: root}
}

// SaveChunk keeps sealed under key, replacing any earlier file as a whole, and returns
// ErrInvalidKey for a key that is not made of canonical identifiers and non-negative numbers. It
// writes to a temporary file and renames it, so a reader never sees a part of a chunk.
func (d *Directory) SaveChunk(_ context.Context, key meetings.ChunkKey, sealed []byte) error {
	location, err := d.locate(key)
	if err != nil {
		return err
	}
	folder := filepath.Dir(location)
	if err := os.MkdirAll(folder, directoryMode); err != nil {
		return fmt.Errorf("create folder: %w", err)
	}
	temporary, err := os.CreateTemp(folder, temporaryStart+"*")
	if err != nil {
		return fmt.Errorf("create temporary file: %w", err)
	}
	if err := writeAndClose(temporary, sealed); err != nil {
		_ = os.Remove(temporary.Name())
		return err
	}
	if err := os.Rename(temporary.Name(), location); err != nil {
		_ = os.Remove(temporary.Name())
		return fmt.Errorf("move chunk into place: %w", err)
	}
	return nil
}

func writeAndClose(file *os.File, content []byte) error {
	_, writeErr := file.Write(content)
	syncErr := file.Sync()
	closeErr := file.Close()
	if err := errors.Join(writeErr, syncErr, closeErr); err != nil {
		return fmt.Errorf("write chunk: %w", err)
	}
	return nil
}

// DeleteMeetingAudio removes every file of the meeting, including a file left half written, and the
// folder that held them. It succeeds when nothing is stored, and returns ErrInvalidKey for identifiers
// that are not canonical, which never reach a path.
func (d *Directory) DeleteMeetingAudio(_ context.Context, organization organizations.ID, meeting meetings.MeetingID) error {
	folder, err := d.meetingFolder(organization, meeting)
	if err != nil {
		return err
	}
	if err := os.RemoveAll(folder); err != nil {
		return fmt.Errorf("delete meeting audio: %w", err)
	}
	return nil
}

func (d *Directory) locate(key meetings.ChunkKey) (string, error) {
	folder, err := d.meetingFolder(key.Organization, key.Meeting)
	if err != nil || key.Segment < 0 || key.Number < 0 {
		return "", ErrInvalidKey
	}
	name := fmt.Sprintf("%d-%d%s", key.Segment, key.Number, fileExtension)
	return filepath.Join(folder, name), nil
}

func (d *Directory) meetingFolder(organization organizations.ID, meeting meetings.MeetingID) (string, error) {
	if !isCanonicalUUID(string(organization)) || !isCanonicalUUID(string(meeting)) {
		return "", ErrInvalidKey
	}
	return filepath.Join(d.root, string(organization), string(meeting)), nil
}

func isCanonicalUUID(raw string) bool {
	parsed, err := uuid.Parse(raw)
	return err == nil && parsed.String() == raw
}
