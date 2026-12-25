import { IonButton } from "@ionic/react";
import { describeError, messages } from "../messages.ts";
import type { TurnPanelProps } from "./TurnEditor.tsx";
import { maxTextLength } from "./TurnTextForm.tsx";
import { useChangeTurn } from "./useTranscript.ts";

const text = messages.transcript;

/** Joins the next turn to this one, saying first which voice the result keeps. */
export function TurnJoinForm({ organizationId, meetingId, turn, next, speakerOf, onChanged }: TurnPanelProps) {
  const { changeTurn } = useChangeTurn(organizationId, meetingId);
  if (next === undefined) {
    return <p>{text.cannotJoin}</p>;
  }
  if (Array.from(`${turn.text} ${next.text}`).length > maxTextLength) {
    return <p>{text.tooLongToJoin}</p>;
  }
  return (
    <>
      <p>{`${text.joinNext} ${speakerOf(next.voice)}:`}</p>
      <blockquote className="next-turn">{next.text === "" ? text.unintelligible : next.text}</blockquote>
      <p>
        {text.joinedVoice} <strong>{speakerOf(turn.voice)}</strong>.
      </p>
      {changeTurn.isError && (
        <p role="alert" className="form-error">
          {describeError(changeTurn.error)}
        </p>
      )}
      <IonButton
        size="small"
        disabled={changeTurn.isPending}
        onClick={() =>
          changeTurn.mutate(
            { change: "join", turn: turn.number, version: turn.version, next: next.number, next_version: next.version },
            { onSuccess: onChanged },
          )
        }
      >
        {text.joinTurns}
      </IonButton>
    </>
  );
}
