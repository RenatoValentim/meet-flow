import { IonButton, IonItem, IonLabel, IonSpinner } from "@ionic/react";
import { messages } from "../messages.ts";
import { useSegmentAudio } from "./useAudio.ts";

/** One recorded segment: a button that loads it, then a player. */
export function SegmentPlayer({ organizationId, meetingId, segment }: { organizationId: string; meetingId: string; segment: number }) {
  const { url, error, loading, load } = useSegmentAudio(organizationId, meetingId, segment);
  const text = messages.meetings;

  return (
    <IonItem lines="none">
      <IonLabel className="ion-text-wrap">
        <h3>{`${text.segment} ${segment}`}</h3>
        {url !== null ? (
          <audio controls autoPlay src={url} aria-label={`${text.segment} ${segment}`} style={{ width: "100%" }} />
        ) : (
          <IonButton size="small" disabled={loading} onClick={() => void load()}>
            {loading ? <IonSpinner name="dots" aria-label={text.preparing} /> : `${text.listen} ${text.segment.toLowerCase()} ${segment}`}
          </IonButton>
        )}
        {error !== null && (
          <p role="alert" className="form-error">
            {error}
          </p>
        )}
      </IonLabel>
    </IonItem>
  );
}
