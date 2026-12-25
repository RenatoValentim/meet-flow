import { IonButton, IonSpinner } from "@ionic/react";
import { useId, useState, type SubmitEventHandler } from "react";
import { describeError, messages } from "../messages.ts";
import type { TranscriptStatus } from "../transcripts/transcriptApi.ts";
import { useTranscript } from "../transcripts/useTranscript.ts";
import type { TranscriptChoice, useDiscardAudio } from "./useDiscardAudio.ts";

const text = messages.discard;

const choices: readonly { value: TranscriptChoice; label: string; effect: string }[] = [
  { value: "keep", label: text.keep, effect: text.keepEffect },
  { value: "erase", label: text.erase, effect: text.eraseEffect },
];

const withoutText: Record<Exclude<TranscriptStatus, "ready">, string> = {
  in_progress: text.stillTranscribing,
  failed: text.noText,
  unavailable: text.noText,
};

interface ChoiceProps {
  chosen: TranscriptChoice | undefined;
  onChoose: (choice: TranscriptChoice) => void;
}

function Choice({ chosen, onChoose }: ChoiceProps) {
  const name = useId();
  return (
    <fieldset className="discard-choices">
      <legend>{text.whatToErase}</legend>
      {choices.map(({ value, label, effect }) => (
        <label key={value}>
          <input type="radio" name={name} value={value} checked={chosen === value} aria-describedby={`${name}-${value}`} onChange={() => onChoose(value)} />
          <span>
            <strong>{label}</strong>
            <span id={`${name}-${value}`}>{effect}</span>
          </span>
        </label>
      ))}
    </fieldset>
  );
}

interface DiscardAudioFormProps {
  organizationId: string;
  meetingId: string;
  discard: ReturnType<typeof useDiscardAudio>;
  onCancel: () => void;
}

/** Asks what to erase, with nothing chosen beforehand, and says that it cannot be undone. */
export function DiscardAudioForm({ organizationId, meetingId, discard, onCancel }: DiscardAudioFormProps) {
  const transcript = useTranscript(organizationId, meetingId);
  const [chosen, setChosen] = useState<TranscriptChoice>();
  const status = transcript.data?.status;
  if (status === undefined) {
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
      <div role="status" aria-label={messages.loading}>
        <IonSpinner />
      </div>
    );
  }
  const undecided = status === "ready" && chosen === undefined;
  const submit: SubmitEventHandler<HTMLFormElement> = (event) => {
    event.preventDefault();
    discard.mutate(status === "ready" ? chosen : undefined);
  };
  return (
    <form onSubmit={submit} aria-labelledby="discard-title">
      <h2 id="discard-title">{text.title}</h2>
      {status === "ready" ? <Choice chosen={chosen} onChoose={setChosen} /> : <p>{withoutText[status]}</p>}
      <p className="form-warning" role="note">
        {text.cannotBeUndone}
      </p>
      {discard.isError && (
        <p role="alert" className="form-error">
          {describeError(discard.error)}
        </p>
      )}
      <IonButton type="submit" expand="block" color="danger" disabled={undecided || discard.isPending}>
        {discard.isPending ? text.discarding : text.confirm[undecided ? "undecided" : chosen === "erase" ? "erase" : "keep"]}
      </IonButton>
      <IonButton expand="block" fill="clear" disabled={discard.isPending} onClick={onCancel}>
        {text.cancel}
      </IonButton>
    </form>
  );
}
