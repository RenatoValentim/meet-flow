package httpapi

import (
	"context"
	"math"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const (
	routeSendChunk = "PUT /organizations/{organization}/meetings/{meeting}/audio/segments/{segment}/chunks/{number}"

	pathSegment = "segment"
	pathNumber  = "number"

	headerChunkChecksum = "X-Chunk-SHA256"
	headerChunkOffset   = "X-Chunk-Offset-Ms"
	headerDeviceSecret  = "X-Recording-Device-Secret"

	maxOffsetMillis = math.MaxInt64 / int64(time.Millisecond)
)

// AudioReceiver receives the audio chunks of recordings.
type AudioReceiver interface {
	ReceiveChunk(
		ctx context.Context, member organizations.Member, id organizations.ID, meeting string, input meetings.ChunkInput,
	) (meetings.ReceivedChunk, error)
}

type chunkResponse struct {
	Segment      int    `json:"segment"`
	Number       int    `json:"number"`
	OffsetMillis int64  `json:"offset_ms"`
	MediaType    string `json:"media_type"`
	SizeBytes    int    `json:"size_bytes"`
	Checksum     string `json:"checksum"`
	Duplicate    bool   `json:"duplicate"`
}

// WithMeetingAudio adds the route through which the recording device sends audio chunks. A chunk is the
// request body, with its media type in Content-Type, its SHA-256 in hexadecimal in X-Chunk-SHA256, its
// start in milliseconds from the recording start in X-Chunk-Offset-Ms, and the recording device secret
// in X-Recording-Device-Secret. It answers 201 for a new chunk and 200 for one already kept.
func WithMeetingAudio(receiver AudioReceiver) Option {
	return func(a *api, mux *http.ServeMux) {
		a.audio = receiver
		mux.HandleFunc(routeSendChunk, a.sendChunk)
	}
}

func (a *api) sendChunk(w http.ResponseWriter, r *http.Request) {
	session, ok := a.authenticateRequest(w, r)
	if !ok {
		return
	}
	input, err := chunkInput(w, r)
	if err != nil {
		a.writeFailure(w, r, err)
		return
	}
	received, err := a.audio.ReceiveChunk(r.Context(), memberOf(session), pathOrganizationID(r), r.PathValue(pathMeeting), input)
	if err != nil {
		a.writeFailure(w, r, err)
		return
	}
	status := http.StatusCreated
	if received.Duplicate {
		status = http.StatusOK
	}
	writeJSON(w, status, chunkResponse{
		Segment: received.Key.Segment, Number: received.Key.Number, OffsetMillis: received.Offset.Milliseconds(),
		MediaType: received.MediaType, SizeBytes: received.Size, Checksum: received.Checksum, Duplicate: received.Duplicate,
	})
}

func chunkInput(w http.ResponseWriter, r *http.Request) (meetings.ChunkInput, error) {
	segment, segmentErr := strconv.Atoi(r.PathValue(pathSegment))
	number, numberErr := strconv.Atoi(r.PathValue(pathNumber))
	offset, offsetErr := strconv.ParseInt(r.Header.Get(headerChunkOffset), 10, 64)
	if segmentErr != nil || numberErr != nil || offsetErr != nil {
		return meetings.ChunkInput{}, meetings.ErrInvalidChunk
	}
	mediaType, _, err := mime.ParseMediaType(r.Header.Get(contentTypeHeader))
	if err != nil {
		mediaType = ""
	}
	return meetings.ChunkInput{
		Segment: segment, Number: number, Offset: time.Duration(min(max(offset, -maxOffsetMillis), maxOffsetMillis)) * time.Millisecond,
		MediaType: mediaType, Checksum: r.Header.Get(headerChunkChecksum), DeviceSecret: r.Header.Get(headerDeviceSecret),
		Audio: http.MaxBytesReader(w, r.Body, meetings.MaxChunkBytes+1),
	}, nil
}
