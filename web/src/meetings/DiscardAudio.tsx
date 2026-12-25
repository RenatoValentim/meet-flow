import { IonButton } from "@ionic/react";
import { useState } from "react";
import { messages } from "../messages.ts";
import { DiscardAudioForm } from "./DiscardAudioForm.tsx";
import type { Meeting } from "./meetingsApi.ts";
import { useDiscardAudio } from "./useDiscardAudio.ts";

const text = messages.discard;

/** Lets who may discard the audio of a recorded meeting do it, and says what was erased once it is done. */
export function DiscardAudio({ organizationId, meeting }: { organizationId: string; meeting: Pick<Meeting, "id" | "can_discard_audio"> }) {
  const discard = useDiscardAudio(organizationId, meeting.id);
  const [asking, setAsking] = useState(false);
  if (discard.isSuccess) {
    return (
      <p role="status" className="form-success">
        {discard.variables === undefined ? text.audioErased : text.done[discard.variables]}
      </p>
    );
  }
  if (meeting.can_discard_audio !== true) {
    return null;
  }
  if (!asking) {
    return (
      <IonButton expand="block" fill="clear" color="danger" onClick={() => setAsking(true)}>
        {text.open}
      </IonButton>
    );
  }
  const stopAsking = () => {
    discard.reset();
    setAsking(false);
  };
  return <DiscardAudioForm organizationId={organizationId} meetingId={meeting.id} discard={discard} onCancel={stopAsking} />;
}
