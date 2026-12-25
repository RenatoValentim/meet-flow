import { IonButton, IonSpinner } from "@ionic/react";
import { useState } from "react";
import type { AudioFetcher } from "../meetings/audioApi.ts";
import { clock } from "../meetings/meetingText.ts";
import type { Meeting } from "../meetings/meetingsApi.ts";
import { describeError, messages } from "../messages.ts";
import { FailedTranscript } from "./FailedTranscript.tsx";
import { ReviewForm } from "./ReviewForm.tsx";
import { ReviewNote } from "./ReviewNote.tsx";
import type { Transcript, TranscriptEntry } from "./transcriptApi.ts";
import { TranscriptSearch } from "./TranscriptSearch.tsx";
import type { CorrectionPlace } from "./TurnEditor.tsx";
import { TurnList } from "./TurnList.tsx";
import { useTranscript } from "./useTranscript.ts";
import { useTranscriptSearch } from "./useTranscriptSearch.ts";
import { useTurnAudio } from "./useTurnAudio.ts";
import { voiceLabels } from "./voiceLabel.ts";
import { VoiceList } from "./VoiceList.tsx";

const text = messages.transcript;

interface TranscriptProps {
  organizationId: string;
  meeting: Pick<Meeting, "id" | "audio_state" | "time_zone">;
  fetcher?: AudioFetcher;
  pollMs?: number;
}

interface ListenableTurnsProps {
  organizationId: string;
  meetingId: string;
  entries: TranscriptEntry[];
  speakerOf: (voice: string) => string;
  search: ReturnType<typeof useTranscriptSearch>;
  correction: CorrectionPlace | undefined;
  fetcher?: AudioFetcher | undefined;
}

function ListenableTurns({ organizationId, meetingId, entries, speakerOf, search, correction, fetcher }: ListenableTurnsProps) {
  const { player, loading, error, playFrom, reportUnplayable } = useTurnAudio(organizationId, meetingId, fetcher);
  const [touched, setTouched] = useState<string | null>(null);
  const label = `${text.playingFrom} ${touched ?? ""}`;
  return (
    <>
      <p>{text.touchToListen}</p>
      <TurnList
        entries={entries}
        speakerOf={speakerOf}
        results={search.results}
        current={search.current}
        correction={correction}
        onListen={(entry, turn) => {
          setTouched(clock(entry.start_ms));
          void playFrom(turn);
        }}
      />
      <div className="turn-player" hidden={touched === null}>
        {error === null ? (
          <p role="status">{loading ? messages.meetings.preparing : label}</p>
        ) : (
          <p role="alert" className="form-error">
            {error}
          </p>
        )}
        <audio ref={player} controls hidden={error !== null} aria-label={label} onError={reportUnplayable} />
      </div>
    </>
  );
}

function Ready({ transcript, organizationId, meeting, fetcher }: TranscriptProps & { transcript: Transcript }) {
  const search = useTranscriptSearch(transcript.entries);
  const speakerOf = voiceLabels(transcript.voices);
  const correction = transcript.can_correct ? { organizationId, meetingId: meeting.id, voices: transcript.voices } : undefined;
  if (!transcript.entries.some((entry) => entry.kind === "turn")) {
    return <p>{text.noSpeech}</p>;
  }
  return (
    <>
      <ReviewNote transcript={transcript} timeZone={meeting.time_zone} />
      {transcript.voices_need_checking && (
        <p className="form-warning" role="note">
          {text.voicesNeedChecking}
        </p>
      )}
      {transcript.can_correct && <VoiceList organizationId={organizationId} meetingId={meeting.id} transcript={transcript} />}
      <TranscriptSearch search={search} />
      {meeting.audio_state === "available" ? (
        <ListenableTurns
          organizationId={organizationId}
          meetingId={meeting.id}
          entries={transcript.entries}
          speakerOf={speakerOf}
          search={search}
          correction={correction}
          fetcher={fetcher}
        />
      ) : (
        <>
          <p>{text.audioGone}</p>
          <TurnList entries={transcript.entries} speakerOf={speakerOf} results={search.results} current={search.current} correction={correction} />
        </>
      )}
      {transcript.can_correct && <ReviewForm organizationId={organizationId} meetingId={meeting.id} transcript={transcript} />}
    </>
  );
}

function Content({ pollMs, ...props }: TranscriptProps) {
  const transcript = useTranscript(props.organizationId, props.meeting.id, pollMs);
  if (transcript.data === undefined) {
    return transcript.isError ? (
      <>
        <p role="alert" className="form-error">
          {describeError(transcript.error)}
        </p>
        <IonButton expand="block" fill="outline" onClick={() => void transcript.refetch()}>
          {messages.retry}
        </IonButton>
      </>
    ) : (
      <div className="ion-text-center ion-padding" role="status" aria-label={messages.loading}>
        <IonSpinner />
      </div>
    );
  }
  switch (transcript.data.status) {
    case "in_progress":
      return <p role="status">{text.inProgress}</p>;
    case "unavailable":
      return <p>{text.unavailable}</p>;
    case "failed":
      return <FailedTranscript organizationId={props.organizationId} meeting={props.meeting} transcript={transcript.data} />;
    case "ready":
      return <Ready {...props} transcript={transcript.data} />;
  }
}

/**
 * The Transcript of a recorded meeting: its state while there is no text, then its turns, which play the audio
 * from where they start for as long as the audio exists.
 */
export function TranscriptSection(props: TranscriptProps) {
  return (
    <section aria-labelledby="transcript-title">
      <h2 id="transcript-title">{text.title}</h2>
      <Content {...props} />
    </section>
  );
}
