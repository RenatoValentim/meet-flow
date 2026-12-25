package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/postgres"
	"github.com/RenatoValentim/meet-flow/internal/transcripts"
)

const (
	transcriptPath    = "/transcript"
	transcriptReady   = "transcript_ready"
	countStoredTurns  = `SELECT count(*) FROM transcript_turns WHERE meeting_id = $1`
	spokenInTheRoom   = "vamos aprovar o orcamento"
	answeredInTheRoom = "de acordo"
)

type scriptedSpeech struct {
	mu     sync.Mutex
	jobs   []transcripts.Job
	heard  []string
	speech transcripts.Speech
	err    error
	during func()
}

func (s *scriptedSpeech) Transcribe(ctx context.Context, job transcripts.Job) (transcripts.Speech, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.jobs = append(s.jobs, job)
	for _, segment := range job.Segments {
		var audio bytes.Buffer
		if err := segment.Audio.Stream(ctx, &audio); err != nil {
			return transcripts.Speech{}, err
		}
		s.heard = append(s.heard, audio.String())
	}
	if s.during != nil {
		s.during()
	}
	return s.speech, s.err
}

type transcriptSetting struct {
	audioSetting
	speech *scriptedSpeech
}

func newTranscriptSetting(t *testing.T) transcriptSetting {
	t.Helper()
	s := transcriptSetting{speech: &scriptedSpeech{speech: transcripts.Speech{SpeakersMatchAcrossSegments: true, Turns: []transcripts.SpokenTurn{
		{Segment: 1, Start: 0, End: 4 * time.Second, Speaker: "s1", Text: spokenInTheRoom},
		{Segment: 1, Start: 4 * time.Second, End: 10 * time.Second, Speaker: "s2", Text: answeredInTheRoom, Overlapping: true},
		{Segment: 2, Start: time.Second, End: 5 * time.Second, Speaker: "s1", Unintelligible: true},
	}}}}
	meeting := newMeetingSetting(t)
	meeting.m.h.deps.speech = s.speech
	meeting.m.h.serve(t.Context())
	s.audioSetting = startedAudioSetting(t, meeting)
	return s
}

func (s transcriptSetting) transcribe(t *testing.T) []transcripts.Failure {
	t.Helper()
	service, err := newTranscriptService(s.m.h.deps, postgres.NewStore(s.m.h.deps.pool), s.m.h.meetings)
	if err != nil {
		t.Fatalf("new transcript service: %v", err)
	}
	failures, err := service.TranscribeWaiting(context.Background())
	if err != nil {
		t.Fatalf("transcribe: %v", err)
	}
	return failures
}

type transcriptView struct {
	Status             string      `json:"status"`
	VoicesNeedChecking bool        `json:"voices_need_checking"`
	CanRetry           bool        `json:"can_retry"`
	RetryFrom          *time.Time  `json:"retry_from"`
	CanCorrect         bool        `json:"can_correct"`
	Revision           int         `json:"revision"`
	Review             *reviewView `json:"review"`
	NeedsNewReview     bool        `json:"needs_new_review"`
	Voices             []voiceView `json:"voices"`
	Entries            []entryView `json:"entries"`
}

type reviewView struct {
	By string    `json:"by"`
	At time.Time `json:"at"`
}

type voiceView struct {
	Voice string `json:"voice"`
	Name  string `json:"name"`
}

type entryView struct {
	Kind        string   `json:"kind"`
	StartMillis int64    `json:"start_ms"`
	EndMillis   int64    `json:"end_ms"`
	Turn        turnView `json:"turn"`
}

type turnView struct {
	Number         int    `json:"number"`
	Version        int    `json:"version"`
	Voice          string `json:"voice"`
	Text           string `json:"text"`
	Overlapping    bool   `json:"overlapping"`
	Unintelligible bool   `json:"unintelligible"`
	Segment        int    `json:"segment"`
	OffsetMillis   int64  `json:"segment_offset_ms"`
}

func (m *member) transcript(session, meeting string) apiResponse {
	return m.h.request(http.MethodGet, organizationURL+m.organization+meetingsPath+"/"+meeting+transcriptPath, session, "")
}

func (m *member) retryTranscript(session, meeting string) apiResponse {
	return m.h.request(http.MethodPost, organizationURL+m.organization+meetingsPath+"/"+meeting+transcriptPath+"/retry", session, "")
}

func (s audioSetting) transcriptAs(t *testing.T, session string) transcriptView {
	t.Helper()
	res := s.m.transcript(session, s.meeting)
	var view transcriptView
	if err := json.Unmarshal(res.body, &view); err != nil || res.status != http.StatusOK {
		t.Fatalf("read transcript: %d %s (%v)", res.status, res.body, err)
	}
	return view
}

func (s audioSetting) transcript(t *testing.T) transcriptView {
	t.Helper()
	return s.transcriptAs(t, s.collaborator.session)
}

func (s audioSetting) storedTurns(t *testing.T) int {
	t.Helper()
	var count int
	if err := s.m.h.pool.QueryRow(t.Context(), countStoredTurns, s.meeting).Scan(&count); err != nil {
		t.Fatalf("count turns: %v", err)
	}
	return count
}
