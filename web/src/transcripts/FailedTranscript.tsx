import { IonButton } from "@ionic/react";
import { formatDate } from "../meetings/meetingText.ts";
import type { Meeting } from "../meetings/meetingsApi.ts";
import { describeError, messages } from "../messages.ts";
import type { Transcript } from "./transcriptApi.ts";
import { useRetryTranscript } from "./useTranscript.ts";

const text = messages.transcript;

interface FailedTranscriptProps {
  organizationId: string;
  meeting: Pick<Meeting, "id" | "audio_state" | "time_zone">;
  transcript: Transcript;
}

/** A Transcript that could not be made: what happened to the audio and, for who may retry it, how or when. */
export function FailedTranscript({ organizationId, meeting, transcript }: FailedTranscriptProps) {
  const retry = useRetryTranscript(organizationId, meeting.id);
  return (
    <>
      <p role="alert" className="form-error">
        {`${text.failed} ${meeting.audio_state === "available" ? text.audioIsSafe : text.cannotRetryWithoutAudio}`}
      </p>
      {transcript.can_retry && (
        <IonButton expand="block" disabled={retry.isPending} onClick={() => retry.mutate()}>
          {retry.isPending ? text.retrying : text.retry}
        </IonButton>
      )}
      {transcript.retry_from !== undefined && <p>{`${text.retryLimit} ${formatDate(transcript.retry_from, meeting.time_zone)}.`}</p>}
      {retry.isError && transcript.retry_from === undefined && (
        <p role="alert" className="form-error">
          {describeError(retry.error)}
        </p>
      )}
    </>
  );
}
