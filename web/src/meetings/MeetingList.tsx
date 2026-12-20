import { IonButton, IonIcon, IonItem, IonLabel, IonList, IonNote, IonSpinner } from "@ionic/react";
import { addOutline } from "ionicons/icons";
import { useNavigate } from "react-router-dom";
import { describeError, messages } from "../messages.ts";
import { statusLabel, whenLabel } from "./meetingText.ts";
import { useMeetings } from "./useMeetings.ts";

export const newMeetingPath = "/meetings/new";
export const meetingPath = (id: string) => `/meetings/${encodeURIComponent(id)}`;

/** The meetings of an Organization, with a way to create one. */
export function MeetingList({ organizationId }: { organizationId: string }) {
  const meetings = useMeetings(organizationId);
  const navigate = useNavigate();
  const text = messages.meetings;

  return (
    <section aria-label={text.title}>
      <IonButton expand="block" onClick={() => void navigate(newMeetingPath)}>
        <IonIcon slot="start" icon={addOutline} />
        {text.create}
      </IonButton>
      {meetings.isPending && (
        <div className="ion-text-center ion-padding" role="status" aria-label={messages.loading}>
          <IonSpinner />
        </div>
      )}
      {meetings.isError && (
        <div>
          <p role="alert" className="form-error">
            {describeError(meetings.error)}
          </p>
          <IonButton expand="block" fill="outline" onClick={() => void meetings.refetch()}>
            {messages.retry}
          </IonButton>
        </div>
      )}
      {meetings.data?.length === 0 && (
        <div className="ion-text-center ion-padding">
          <p>{text.empty}</p>
          <p>{text.emptyHint}</p>
        </div>
      )}
      {meetings.data !== undefined && meetings.data.length > 0 && (
        <IonList inset>
          {meetings.data.map((meeting) => (
            <IonItem key={meeting.id} button detail onClick={() => void navigate(meetingPath(meeting.id))}>
              <IonLabel>
                <h2>{meeting.title}</h2>
                <p>{whenLabel(meeting)}</p>
              </IonLabel>
              <IonNote slot="end">{statusLabel(meeting.status)}</IonNote>
            </IonItem>
          ))}
        </IonList>
      )}
    </section>
  );
}
