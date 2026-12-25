import { IonBackButton, IonItem, IonLabel, IonList } from "@ionic/react";
import { useParams } from "react-router-dom";
import { useSession } from "../auth/useSession.ts";
import { DiscardAudio } from "../meetings/DiscardAudio.tsx";
import { SegmentPlayer } from "../meetings/SegmentPlayer.tsx";
import { audioLabel, durationLabel, formatDate, gapLabel, statusLabel, whenLabel } from "../meetings/meetingText.ts";
import type { Meeting } from "../meetings/meetingsApi.ts";
import { useSegmentCount } from "../meetings/useAudio.ts";
import { isDefinite, useMeeting } from "../meetings/useMeetings.ts";
import { RecordingPanel } from "../recording/RecordingPanel.tsx";
import { TranscriptSection } from "../transcripts/TranscriptSection.tsx";
import { describeError, messages } from "../messages.ts";
import { FailurePage, LoadingPage } from "./StatusPage.tsx";
import { PageShell } from "./PageShell.tsx";

const text = messages.meetings;

function Audio({ organizationId, meeting }: { organizationId: string; meeting: Meeting }) {
  const listenable = meeting.status === "recorded" && meeting.audio_state === "available";
  const segments = useSegmentCount(organizationId, meeting.id, listenable);

  if (!listenable) {
    return meeting.status === "scheduled" || meeting.status === "recording" || meeting.status === "paused" ? (
      <p>{text.noAudioYet}</p>
    ) : null;
  }
  if (segments.isError && segments.data === undefined) {
    return (
      <p role="alert" className="form-error">
        {describeError(segments.error)}
      </p>
    );
  }
  if (segments.data === undefined) {
    return <p role="status">{text.preparing}</p>;
  }
  return (
    <IonList inset>
      {Array.from({ length: segments.data }, (_, index) => (
        <SegmentPlayer key={index + 1} organizationId={organizationId} meetingId={meeting.id} segment={index + 1} />
      ))}
    </IonList>
  );
}

function Details({ organizationId, meeting }: { organizationId: string; meeting: Meeting }) {
  const recording = meeting.recording;
  const gaps = recording?.gaps ?? [];
  const duration = durationLabel(meeting);
  return (
    <>
      <IonList inset>
        <IonItem>
          <IonLabel>
            <p>{text.state}</p>
            <h2>{statusLabel(meeting.status)}</h2>
          </IonLabel>
        </IonItem>
        <IonItem>
          <IonLabel>
            <p>{text.scheduledFor}</p>
            <h2>{whenLabel(meeting)}</h2>
          </IonLabel>
        </IonItem>
        {meeting.confidential && (
          <IonItem>
            <IonLabel>{text.confidential}</IonLabel>
          </IonItem>
        )}
        {meeting.agenda !== "" && (
          <IonItem>
            <IonLabel className="ion-text-wrap">
              <p>{text.agenda}</p>
              <h2>{meeting.agenda}</h2>
            </IonLabel>
          </IonItem>
        )}
        {duration !== null && (
          <IonItem>
            <IonLabel>
              <p>{text.duration}</p>
              <h2>{duration}</h2>
            </IonLabel>
          </IonItem>
        )}
        {recording !== undefined && (
          <IonItem>
            <IonLabel className="ion-text-wrap">
              <p>{text.gaps}</p>
              <h2>{gaps.length === 0 ? text.noGaps : text.gapsExplanation}</h2>
              {gaps.map((gap) => (
                <p key={gap.start_ms}>{gapLabel(gap)}</p>
              ))}
              {!recording.complete && <p>{text.incomplete}</p>}
            </IonLabel>
          </IonItem>
        )}
        <IonItem>
          <IonLabel className="ion-text-wrap">
            <p>{text.audio}</p>
            <h2>{audioLabel(meeting.audio_state)}</h2>
            {meeting.audio_state === "available" && meeting.audio_expires_at !== null && (
              <p>{`${text.audioAvailableUntil} ${formatDate(meeting.audio_expires_at, meeting.time_zone)}`}</p>
            )}
          </IonLabel>
        </IonItem>
      </IonList>
      <Audio organizationId={organizationId} meeting={meeting} />
      {meeting.status === "recorded" && <DiscardAudio organizationId={organizationId} meeting={meeting} />}
      {meeting.status === "recorded" && <TranscriptSection organizationId={organizationId} meeting={meeting} />}
    </>
  );
}

function pauseOthers(container: HTMLElement, playing: EventTarget): void {
  for (const audio of container.querySelectorAll("audio")) {
    if (audio !== playing) {
      audio.pause();
    }
  }
}

function Loaded({ organizationId, meetingId }: { organizationId: string; meetingId: string }) {
  const meeting = useMeeting(organizationId, meetingId);
  if (meeting.isPending) {
    return <LoadingPage />;
  }
  if (meeting.isError && (meeting.data === undefined || isDefinite(meeting.error))) {
    return <FailurePage text={describeError(meeting.error)} onRetry={() => void meeting.refetch()} />;
  }
  return (
    <PageShell title={meeting.data.title} start={<><IonBackButton defaultHref="/" text={text.back} /></>}>
      <RecordingPanel organizationId={organizationId} meeting={meeting.data} />
      <div onPlayCapture={(event) => pauseOthers(event.currentTarget, event.target)}>
        <Details organizationId={organizationId} meeting={meeting.data} />
      </div>
    </PageShell>
  );
}

export function MeetingPage() {
  const session = useSession();
  const { meetingId } = useParams();
  const organizationId = session.data?.active_organization_id;
  if (organizationId === undefined || meetingId === undefined) {
    return <FailurePage text={messages.home.noOrganization} onRetry={() => void session.refetch()} />;
  }
  return <Loaded organizationId={organizationId} meetingId={meetingId} />;
}
