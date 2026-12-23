package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const routeFinishRecording = "POST /organizations/{organization}/meetings/{meeting}/finish"

// RecordingFinisher finishes the recording of meetings.
type RecordingFinisher interface {
	Finish(
		ctx context.Context, member organizations.Member, id organizations.ID, meeting string, input meetings.FinishInput,
	) (meetings.Meeting, error)
}

type declaredSegmentRequest struct {
	Segment   int   `json:"segment"`
	Chunks    int   `json:"chunks"`
	EndMillis int64 `json:"end_offset_ms"`
}

type finishRequest struct {
	Segments []declaredSegmentRequest `json:"segments"`
}

type gapResponse struct {
	StartMillis int64 `json:"start_ms"`
	EndMillis   int64 `json:"end_ms"`
}

type recordingResponse struct {
	DurationMillis int64         `json:"duration_ms"`
	Complete       bool          `json:"complete"`
	Gaps           []gapResponse `json:"gaps"`
}

// WithRecordingFinish adds the route that finishes a recording. Its body is {"segments": [{"segment",
// "chunks", "end_offset_ms"}]}, one entry for each segment of the recording, with the number of chunks
// it has and where it ends in milliseconds from the recording start. It answers 200 with the meeting,
// also when the recording was finished before, in which case nothing changes.
func WithRecordingFinish(finisher RecordingFinisher) Option {
	return func(a *api, mux *http.ServeMux) {
		a.finisher = finisher
		mux.HandleFunc(routeFinishRecording, a.finishRecording)
	}
}

func (a *api) finishRecording(w http.ResponseWriter, r *http.Request) {
	session, ok := a.authenticateRequest(w, r)
	if !ok {
		return
	}
	var request finishRequest
	if !decodeStrictUpTo(w, r, &request, maxMeetingBodyBytes) {
		return
	}
	segments := make([]meetings.SegmentDeclaration, len(request.Segments))
	for i, declared := range request.Segments {
		segments[i] = meetings.SegmentDeclaration{
			Segment: declared.Segment, Chunks: declared.Chunks, End: time.Duration(min(declared.EndMillis, maxOffsetMillis)) * time.Millisecond,
		}
	}
	finished, err := a.finisher.Finish(r.Context(), memberOf(session), pathOrganizationID(r), r.PathValue(pathMeeting),
		meetings.FinishInput{Segments: segments})
	if err != nil {
		a.writeFailure(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, presentMeeting(finished))
}

const deadlineLayout = "2006-01-02T15:04:05.000Z07:00"

func presentRecording(response meetingResponse, meeting meetings.Meeting) meetingResponse {
	if deadline, open := meeting.RecordingDeadline(); open {
		formatted := deadline.UTC().Format(deadlineLayout)
		response.Deadline = &formatted
	}
	if meeting.AudioState != "" {
		state := string(meeting.AudioState)
		response.AudioState = &state
	}
	if expires := meeting.AudioExpiresAt(); expires != nil {
		formatted := expires.UTC().Format(time.RFC3339)
		response.AudioExpiresAt = &formatted
	}
	if meeting.Recording == nil {
		return response
	}
	gaps := make([]gapResponse, len(meeting.Recording.Gaps))
	for i, gap := range meeting.Recording.Gaps {
		gaps[i] = gapResponse{StartMillis: gap.Start.Milliseconds(), EndMillis: gap.End.Milliseconds()}
	}
	response.Recording = &recordingResponse{
		DurationMillis: meeting.Recording.Duration.Milliseconds(), Complete: meeting.Recording.Complete, Gaps: gaps,
	}
	return response
}
