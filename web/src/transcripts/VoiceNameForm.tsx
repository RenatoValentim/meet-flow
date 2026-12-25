import { IonButton } from "@ionic/react";
import { useId, useState, type SubmitEventHandler } from "react";
import { useParticipants } from "../meetings/useParticipants.ts";
import { describeError, messages } from "../messages.ts";
import type { IdentifiedVoice } from "./transcriptApi.ts";
import { useNameVoice } from "./useTranscript.ts";
import { anonymousLabel } from "./voiceLabel.ts";

const text = messages.transcript;
const maxNameLength = 200;

interface VoiceNameFormProps {
  organizationId: string;
  meetingId: string;
  voice: IdentifiedVoice;
  onClose: () => void;
}

/** Says who a voice is: one touch on a participant, or a typed name for whoever is not on the list. */
export function VoiceNameForm({ organizationId, meetingId, voice, onClose }: VoiceNameFormProps) {
  const participants = useParticipants(organizationId, meetingId);
  const change = useNameVoice(organizationId, meetingId);
  const [typed, setTyped] = useState("");
  const field = useId();
  const invited = [...new Set((participants.data ?? []).flatMap(({ name }) => name ?? []))];
  const save = (name: string | null) => change.mutate({ voice: voice.voice, name }, { onSuccess: onClose });
  const submit: SubmitEventHandler<HTMLFormElement> = (event) => {
    event.preventDefault();
    save(typed);
  };
  return (
    <form className="voice-form" aria-label={`${text.whoIs} ${anonymousLabel(voice.voice)}?`} onSubmit={submit}>
      {invited.length > 0 && (
        <>
          <p>{text.pickParticipant}</p>
          <div className="voice-choices">
            {invited.map((name) => (
              <IonButton key={name} size="small" fill={name === voice.name ? "solid" : "outline"} disabled={change.isPending} onClick={() => save(name)}>
                {name}
              </IonButton>
            ))}
          </div>
        </>
      )}
      {participants.isError && <p>{text.participantsUnavailable}</p>}
      <label htmlFor={field}>{invited.length > 0 ? text.otherName : text.typeName}</label>
      <input id={field} className="text-control" autoComplete="off" maxLength={maxNameLength} value={typed} onChange={(event) => setTyped(event.target.value)} />
      {change.isError && (
        <p role="alert" className="form-error">
          {describeError(change.error)}
        </p>
      )}
      <div className="voice-choices">
        <IonButton type="submit" size="small" disabled={change.isPending || typed.trim() === ""}>
          {text.saveName}
        </IonButton>
        {voice.name !== undefined && (
          <IonButton size="small" fill="outline" disabled={change.isPending} onClick={() => save(null)}>
            {text.removeName}
          </IonButton>
        )}
        <IonButton size="small" fill="clear" onClick={onClose}>
          {messages.meetings.cancel}
        </IonButton>
      </div>
    </form>
  );
}
