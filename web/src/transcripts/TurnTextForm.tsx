import { IonButton } from "@ionic/react";
import { useId, useState, type SubmitEventHandler } from "react";
import { describeError, messages } from "../messages.ts";
import type { TurnPanelProps } from "./TurnEditor.tsx";
import { useChangeTurn } from "./useTranscript.ts";

const text = messages.transcript;
/** How many characters the text of a turn may have. */
export const maxTextLength = 10_000;
const visibleRows = 4;
const count = new Intl.NumberFormat("pt-BR");

/**
 * Corrects the text of a turn. When somebody else corrected it meanwhile, it says so and keeps what was typed; saving
 * again then replaces the text the page shows by that time.
 */
export function TurnTextForm({ organizationId, meetingId, turn, canListen, onChanged }: TurnPanelProps) {
  const { changeTurn, currentVersion } = useChangeTurn(organizationId, meetingId);
  const [version, setVersion] = useState(turn.version);
  const [typed, setTyped] = useState(turn.text);
  const field = useId();
  const limit = useId();
  const length = Array.from(typed.trim()).length;
  const excess = length - maxTextLength;
  const submit: SubmitEventHandler<HTMLFormElement> = (event) => {
    event.preventDefault();
    changeTurn.mutate(
      { change: "text", turn: turn.number, version, text: typed },
      { onSuccess: onChanged, onError: () => setVersion(currentVersion(turn.number) ?? version) },
    );
  };
  return (
    <form onSubmit={submit}>
      <label htmlFor={field}>{text.correctedText}</label>
      <textarea
        id={field}
        className="text-control"
        rows={visibleRows}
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
      {changeTurn.isError && (
        <p role="alert" className="form-error">
          {describeError(changeTurn.error)}
        </p>
      )}
      <div className="voice-choices">
        <IonButton type="submit" size="small" disabled={changeTurn.isPending || length === 0 || excess > 0}>
          {text.saveText}
        </IonButton>
      </div>
    </form>
  );
}
