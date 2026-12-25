import { IonButton } from "@ionic/react";
import { describeError, messages } from "../messages.ts";
import type { TurnPanelProps } from "./TurnEditor.tsx";
import { useChangeTurn } from "./useTranscript.ts";
import { anonymousLabel } from "./voiceLabel.ts";

const text = messages.transcript;
const newVoice = "";

/** Gives a turn to another voice of the Transcript, or to a new one. */
export function TurnVoiceForm({ organizationId, meetingId, turn, voices, onChanged }: TurnPanelProps) {
  const { changeTurn } = useChangeTurn(organizationId, meetingId);
  const giveTo = (voice: string) => changeTurn.mutate({ change: "voice", turn: turn.number, version: turn.version, voice }, { onSuccess: onChanged });
  return (
    <>
      <p>{text.whoSaidIt}</p>
      <div className="voice-choices">
        {voices
          .filter(({ voice }) => voice !== turn.voice)
          .map(({ voice, name }) => (
            <IonButton key={voice} size="small" fill="outline" disabled={changeTurn.isPending} onClick={() => giveTo(voice)}>
              {name === undefined ? anonymousLabel(voice) : `${name} (${anonymousLabel(voice)})`}
            </IonButton>
          ))}
        <IonButton size="small" fill="outline" disabled={changeTurn.isPending} onClick={() => giveTo(newVoice)}>
          {text.newVoice}
        </IonButton>
      </div>
      {changeTurn.isError && (
        <p role="alert" className="form-error">
          {describeError(changeTurn.error)}
        </p>
      )}
    </>
  );
}
