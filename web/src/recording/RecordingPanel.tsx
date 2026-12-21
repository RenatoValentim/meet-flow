import { IonAlert, IonButton, IonCheckbox, IonSpinner, useIonViewWillLeave } from "@ionic/react";
import { useEffect, useRef, useState } from "react";
import { describeError, messages } from "../messages.ts";
import { clock } from "../meetings/meetingText.ts";
import type { Meeting } from "../meetings/meetingsApi.ts";
import { discardingSink } from "./chunkSink.ts";
import { LevelMeter } from "./LevelMeter.tsx";
import type { MicrophoneFailure } from "./microphone.ts";
import { elapsedMs, isNearDeadline } from "./recordingClock.ts";
import { useRecordingNotice } from "./recordingApi.ts";
import { useLowStorage } from "./storage.ts";
import { useNow } from "./useNow.ts";
import { useRecordingSession } from "./useRecordingSession.ts";
import { useWakeLock } from "./useWakeLock.ts";

const text = messages.recording;

const failureText: Record<MicrophoneFailure, string> = {
  denied: text.microphoneDenied,
  missing: text.microphoneMissing,
  unavailable: text.microphoneUnavailable,
};

type Session = ReturnType<typeof useRecordingSession>;

function Preparation({ organizationId, session, meeting }: { organizationId: string; session: Session; meeting: Meeting }) {
  const notice = useRecordingNotice(organizationId, meeting.status === "scheduled");
  const lowStorage = useLowStorage();
  const [confirmedNotice, setConfirmedNotice] = useState<string | null>(null);
  const microphone = session.microphone;
  const confirmed = notice.data !== undefined && confirmedNotice === notice.data.id;
  const testing = microphone.state === "opening";
  const ready = microphone.state === "ready";

  return (
    <section aria-label={text.title}>
      <p>{text.requirements}</p>
      {lowStorage && (
        <p role="alert" className="form-warning">
          {text.lowStorage}
        </p>
      )}
      <h2>{text.noticeTitle}</h2>
      {notice.isPending && (
        <div className="ion-text-center ion-padding" role="status" aria-label={messages.loading}>
          <IonSpinner />
        </div>
      )}
      {notice.isError && (
        <div>
          <p role="alert" className="form-error">
            {describeError(notice.error)}
          </p>
          <IonButton expand="block" fill="outline" onClick={() => void notice.refetch()}>
            {messages.retry}
          </IonButton>
        </div>
      )}
      {notice.data !== undefined && (
        <>
          <blockquote>{notice.data.text}</blockquote>
          <IonCheckbox
            labelPlacement="end"
            justify="start"
            checked={confirmed}
            onIonChange={(event) => setConfirmedNotice(event.detail.checked ? notice.data.id : null)}
          >
            {text.confirmNotice}
          </IonCheckbox>
        </>
      )}
      <IonButton expand="block" fill="outline" disabled={testing} onClick={() => void session.testMicrophone()}>
        {ready || microphone.state === "denied" ? text.testAgain : text.testMicrophone}
      </IonButton>
      {testing && <p role="status">{text.testing}</p>}
      {ready && (
        <>
          <p role="status">{text.microphoneReady}</p>
          <p>{text.speakHint}</p>
          <LevelMeter stream={microphone.stream} />
        </>
      )}
      {(microphone.state === "denied" || microphone.state === "missing" || microphone.state === "unavailable") && (
        <p role="alert" className="form-error">
          {failureText[microphone.state]}
        </p>
      )}
      {session.error !== null && (
        <p role="alert" className="form-error">
          {session.error}
        </p>
      )}
      <IonButton
        expand="block"
        disabled={!confirmed || !ready || session.busy}
        onClick={() => {
          if (notice.data !== undefined) {
            void session.start(notice.data.id).then(() => void notice.refetch());
          }
        }}
      >
        {session.busy ? text.starting : text.start}
      </IonButton>
    </section>
  );
}

function Active({ session, meeting, now }: { session: Session; meeting: Meeting; now: number }) {
  const [confirmingEnd, setConfirmingEnd] = useState(false);
  const recording = session.phase === "recording";
  const deadline = meeting.recording_deadline;
  const wakeLock = useWakeLock(recording);
  const near = deadline !== undefined && isNearDeadline(deadline, now);
  const ending = session.phase === "ending";

  return (
    <section aria-label={text.title}>
      <h2>{recording ? text.recording : text.paused}</h2>
      <div className="recording-timer" role="timer" aria-label={text.elapsed}>
        {clock(deadline === undefined ? 0 : elapsedMs(deadline, now))}
      </div>
      {recording && <LevelMeter stream={session.microphone.stream} />}
      <p className="form-warning" role="note">
        {text.keepOpen}
      </p>
      {wakeLock.failed && (
        <p role="alert" className="form-warning">
          {text.wakeLockFailed}
        </p>
      )}
      {near && (
        <p role="alert" className="form-warning">
          {text.nearLimit}
        </p>
      )}
      {session.error !== null && (
        <p role="alert" className="form-error">
          {session.error}
        </p>
      )}
      {session.microphone.state === "denied" || session.microphone.state === "missing" || session.microphone.state === "unavailable" ? (
        <p role="alert" className="form-error">
          {failureText[session.microphone.state]}
        </p>
      ) : null}
      {ending ? (
        <IonButton expand="block" disabled={session.busy} onClick={() => void session.end()}>
          {session.busy ? text.ending : text.retryEnd}
        </IonButton>
      ) : (
        <>
          {recording ? (
            <IonButton expand="block" fill="outline" disabled={session.busy} onClick={() => void session.pause()}>
              {text.pause}
            </IonButton>
          ) : (
            <IonButton expand="block" disabled={session.busy} onClick={() => void session.resume()}>
              {text.resume}
            </IonButton>
          )}
          <IonButton expand="block" color="danger" disabled={session.busy} onClick={() => setConfirmingEnd(true)}>
            {text.end}
          </IonButton>
        </>
      )}
      <IonAlert
        isOpen={confirmingEnd}
        header={text.confirmEndTitle}
        message={text.confirmEndBody}
        onDidDismiss={() => setConfirmingEnd(false)}
        buttons={[
          { text: text.cancel, role: "cancel" },
          { text: text.end, role: "destructive", handler: () => void session.end() },
        ]}
      />
    </section>
  );
}

/**
 * The recording controls of a meeting: the Recording Notice, the microphone test, then start, pause,
 * resume, and end. A recording already under way that this screen did not start is not handled here.
 */
export function RecordingPanel({ organizationId, meeting }: { organizationId: string; meeting: Meeting }) {
  const session = useRecordingSession({ organizationId, meeting, sink: discardingSink });
  useIonViewWillLeave(session.leave);
  const active = session.phase !== "idle";
  const now = useNow();
  const [limitReached, setLimitReached] = useState(false);
  const ending = useRef(false);
  const deadline = meeting.recording_deadline;

  useEffect(() => {
    if (!active || session.phase === "ending" || session.busy || ending.current || deadline === undefined) {
      return;
    }
    if (now >= Date.parse(deadline)) {
      ending.current = true;
      void session.end().finally(() => {
        ending.current = false;
        setLimitReached(true);
      });
    }
  }, [active, now, deadline, session]);

  if (session.finished) {
    return (
      <section aria-label={text.title}>
        {limitReached && <p role="status">{text.limitReached}</p>}
        <p role="status">{text.endedHint}</p>
      </section>
    );
  }
  if (active) {
    return <Active session={session} meeting={meeting} now={now} />;
  }
  if (meeting.status === "scheduled") {
    return <Preparation organizationId={organizationId} session={session} meeting={meeting} />;
  }
  return null;
}
