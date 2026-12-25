import { IonButton } from "@ionic/react";
import { useId, useState, type SubmitEventHandler } from "react";
import { describeError, messages } from "../messages.ts";
import type { Turn } from "./transcriptApi.ts";
import { useCorrectTurn } from "./useTranscript.ts";

const text = messages.transcript;
const maxTextLength = 10_000;
const visibleRows = 4;
const count = new Intl.NumberFormat("pt-BR");

/** Which meeting a correction belongs to. */
export interface CorrectionPlace {
  organizationId: string;
  meetingId: string;
}

interface TurnTextFormProps extends CorrectionPlace {
  turn: Turn;
  label: string;
  canListen: boolean;
  onClose: () => void;
}

/**
 * Corrects the text of a turn. When somebody else corrected it meanwhile, it says so and keeps what was typed; saving
 * again then replaces the text the page shows by that time.
 */
export function TurnTextForm({ organizationId, meetingId, turn, label, canListen, onClose }: TurnTextFormProps) {
  const { correct, currentVersion } = useCorrectTurn(organizationId, meetingId);
  const [version, setVersion] = useState(turn.version);
  const [typed, setTyped] = useState(turn.text);
  const field = useId();
  const limit = useId();
  const length = Array.from(typed.trim()).length;
  const excess = length - maxTextLength;
  const submit: SubmitEventHandler<HTMLFormElement> = (event) => {
    event.preventDefault();
    correct.mutate({ turn: turn.number, version, text: typed }, { onSuccess: onClose, onError: () => setVersion(currentVersion(turn.number) ?? version) });
  };
  return (
    <form className="turn-form" aria-label={label} onSubmit={submit}>
      <label htmlFor={field}>{text.correctedText}</label>
      <textarea
        id={field}
        className="text-control"
        rows={visibleRows}
        autoFocus
        aria-describedby={limit}
        aria-invalid={excess > 0}
        value={typed}
        onChange={(event) => setTyped(event.target.value)}
      />
      <p id={limit} className="turn-limit">
        {`${count.format(length)} ${text.ofCharacters} ${count.format(maxTextLength)} ${text.characters}`}
      </p>
      {canListen && <p className="turn-limit">{text.listenWhileCorrecting}</p>}
      {excess > 0 && (
        <p role="alert" className="form-error">
          {`${text.textTooLong} ${count.format(excess)}.`}
        </p>
      )}
      {correct.isError && (
        <p role="alert" className="form-error">
          {describeError(correct.error)}
        </p>
      )}
      <div className="voice-choices">
        <IonButton type="submit" size="small" disabled={correct.isPending || length === 0 || excess > 0}>
          {text.saveText}
        </IonButton>
        <IonButton size="small" fill="clear" onClick={onClose}>
          {messages.meetings.cancel}
        </IonButton>
      </div>
    </form>
  );
}
