package main

import (
	"bytes"
	"context"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
	"github.com/RenatoValentim/meet-flow/internal/secretbox"
)

const (
	notRecordingDevice  = "not_recording_device"
	sendAudioDenied     = "send_audio_denied"
	chunkConflict       = "chunk_conflict"
	chunkChecksumFailed = "chunk_checksum_mismatch"
	chunkTooLarge       = "chunk_too_large"
	unsupportedFormat   = "unsupported_audio_format"
	invalidChunk        = "invalid_chunk"
	notAcceptingAudio   = "meeting_not_accepting_audio"
	selectChunks        = `SELECT segment, number, offset_ms, media_type, size_bytes FROM audio_chunks WHERE meeting_id = $1 ORDER BY segment, number`
)

func TestAcceptanceTheRecordingDeviceSendsAChunkThatIsStoredEncryptedAndPlacedInTime(t *testing.T) {
	s := newAudioSetting(t)
	audio := "the room says hello"

	res := s.send(s.chunk(2, 7, audio))

	if res.status != http.StatusCreated || res.field(t, "checksum") != hex.EncodeToString(sha256Of(audio)) ||
		!strings.Contains(string(res.body), `"segment":2`) || !strings.Contains(string(res.body), `"number":7`) ||
		!strings.Contains(string(res.body), `"offset_ms":35000`) || !strings.Contains(string(res.body), `"duplicate":false`) {
		t.Fatalf("send: %d %s", res.status, res.body)
	}
	var segment, number, size int
	var offset int64
	var mediaType string
	if err := s.m.h.pool.QueryRow(context.Background(), selectChunks, s.meeting).Scan(&segment, &number, &offset, &mediaType, &size); err != nil {
		t.Fatalf("read chunk: %v", err)
	}
	if segment != 2 || number != 7 || offset != 35000 || mediaType != "audio/webm" || size != len(audio) {
		t.Fatalf("stored chunk %d/%d at %d, %s, %d bytes", segment, number, offset, mediaType, size)
	}
	files := s.storedFiles(t)
	if len(files) != 1 {
		t.Fatalf("files %d", len(files))
	}
	box, err := secretbox.New(s.key, bytes.NewReader(nil))
	if err != nil {
		t.Fatalf("box: %v", err)
	}
	owner := meetings.ChunkKey{Organization: organizations.ID(s.m.organization), Meeting: meetings.MeetingID(s.meeting), Segment: 2, Number: 7}.Owner()
	for path, sealed := range files {
		opened, openErr := box.Open(sealed, owner)
		if bytes.Contains(sealed, []byte(audio)) || openErr != nil || string(opened) != audio || !strings.HasPrefix(path, s.m.h.audioDirectory) {
			t.Errorf("file %s: plaintext on disk %v, open error %v, opened %q", path, bytes.Contains(sealed, []byte(audio)), openErr, opened)
		}
		swapped := meetings.ChunkKey{Organization: organizations.ID(s.m.organization), Meeting: meetings.MeetingID(s.meeting), Segment: 2, Number: 8}.Owner()
		if _, err := box.Open(sealed, swapped); err == nil {
			t.Errorf("the file opens for another chunk")
		}
	}
}

func TestAcceptanceChunksSentBeforeAndAfterADroppedConnectionAreAllKeptOnceEach(t *testing.T) {
	s := newAudioSetting(t)
	for _, number := range []int{1, 2} {
		if res := s.send(s.chunk(1, number, "audio "+strconv.Itoa(number))); res.status != http.StatusCreated {
			t.Fatalf("chunk %d: %d %s", number, res.status, res.body)
		}
	}
	s.m.h.dropConnectionDuringUpload(s.m, s.collaborator.session, s.meeting, s.chunk(1, 3, strings.Repeat("late ", 400)))

	after := s.send(s.chunk(1, 4, "audio 4"))
	late := s.send(s.chunk(1, 3, strings.Repeat("late ", 400)))
	again := s.send(s.chunk(1, 2, "audio 2"))
	laterAgain := s.send(s.chunk(1, 3, strings.Repeat("late ", 400)))

	if after.status != http.StatusCreated || late.status != http.StatusCreated {
		t.Fatalf("after %d %s, late %d %s", after.status, after.body, late.status, late.body)
	}
	if again.status != http.StatusOK || laterAgain.status != http.StatusOK || !strings.Contains(string(again.body), `"duplicate":true`) {
		t.Fatalf("again %d %s, later again %d %s", again.status, again.body, laterAgain.status, laterAgain.body)
	}
	if s.rows(t) != 4 || len(s.storedFiles(t)) != 4 {
		t.Fatalf("rows %d, files %d", s.rows(t), len(s.storedFiles(t)))
	}
}

func TestAcceptanceTheSameBytesSentAgainStoreNothingAndOtherBytesUnderTheSameIdentityAreRefused(t *testing.T) {
	s := newAudioSetting(t)
	s.send(s.chunk(1, 1, "original"))
	before := s.storedFiles(t)

	same := s.send(s.chunk(1, 1, "original"))
	other := s.send(s.chunk(1, 1, "replacement"))
	moved := s.chunk(1, 1, "original")
	moved.offsetMillis = "1"
	elsewhere := s.send(moved)

	if same.status != http.StatusOK || other.status != http.StatusConflict || other.errorCode(t) != chunkConflict ||
		elsewhere.status != http.StatusConflict || elsewhere.errorCode(t) != chunkConflict {
		t.Fatalf("same %d %s, other %d %s, moved %d %s", same.status, same.body, other.status, other.body, elsewhere.status, elsewhere.body)
	}
	after := s.storedFiles(t)
	for path, content := range before {
		if !bytes.Equal(after[path], content) {
			t.Errorf("the chunk on disk changed")
		}
	}
	if s.rows(t) != 1 || len(after) != 1 {
		t.Fatalf("rows %d, files %d", s.rows(t), len(after))
	}
}

func TestAcceptanceAChunkWhoseChecksumDoesNotMatchIsRefusedAndNothingIsStored(t *testing.T) {
	s := newAudioSetting(t)
	wrong := s.chunk(1, 1, "audio")
	wrong.checksum = hex.EncodeToString(sha256Of("different"))
	malformed := s.chunk(1, 2, "audio")
	malformed.checksum = "not-hex"

	mismatch := s.send(wrong)
	notHex := s.send(malformed)

	if mismatch.status != http.StatusUnprocessableEntity || mismatch.errorCode(t) != chunkChecksumFailed ||
		notHex.status != http.StatusBadRequest || notHex.errorCode(t) != invalidChunk {
		t.Fatalf("mismatch %d %s, malformed %d %s", mismatch.status, mismatch.body, notHex.status, notHex.body)
	}
	if s.rows(t) != 0 || len(s.storedFiles(t)) != 0 {
		t.Fatalf("rows %d, files %d", s.rows(t), len(s.storedFiles(t)))
	}
}
