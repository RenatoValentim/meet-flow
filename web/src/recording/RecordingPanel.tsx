import { IonAlert, IonButton, IonCheckbox, IonSpinner, useIonViewWillLeave } from "@ionic/react";
import { useQueryClient } from "@tanstack/react-query";
import { useEffect, useRef, useState } from "react";
import { describeCode, describeError, messages, uploadProgress } from "../messages.ts";
import { clock } from "../meetings/meetingText.ts";
import { meetingKey, type Meeting } from "../meetings/meetingsApi.ts";
import { LevelMeter } from "./LevelMeter.tsx";
import type { MicrophoneFailure } from "./microphone.ts";
import { elapsedMs, isNearDeadline } from "./recordingClock.ts";
import { useRecordingNotice } from "./recordingApi.ts";
import { useUploadStatus } from "./RecordingQueueProvider.tsx";
import type { UploadStatus } from "./recordingQueue.ts";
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

function Uploads({ status, announce }: { status: UploadStatus | undefined; announce: boolean }) {
  if (status === undefined) {
    return null;
  }
  const waitingToFinish = status.ended && !status.finishSent;
  return (
    <>
      {(status.waiting > 0 || waitingToFinish) && (
        <p role={announce ? "status" : undefined}>{uploadProgress(status.total - status.waiting, status.total)}</p>
      )}
      {status.retrying && (
        <p role="status" className="form-warning">
          {text.uploadOffline}
        </p>
      )}
      {status.blocked !== null && (
        <p role="alert" className="form-error">
          {`${text.uploadBlocked} ${describeCode(status.blocked)}`}
        </p>
      )}
    </>
  );
}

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
            <div className="ion-text-wrap">{text.confirmNotice}</div>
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

function Active({ session, meeting, now, upload }: { session: Session; meeting: Meeting; now: number; upload: UploadStatus | undefined }) {
  const [confirmingEnd, setConfirmingEnd] = useState(false);
  const recording = session.phase === "recording";
  const deadline = meeting.recording_deadline;
  const wakeLock = useWakeLock(recording);
  const near = deadline !== undefined && isNearDeadline(deadline, now);
  const ending = session.phase === "ending";
  const interrupted = session.phase === "interrupted";

  return (
    <section aria-label={text.title}>
      {interrupted ? (
        <div role="alert" className="interruption-alert">
          <h2>{text.interrupted}</h2>
          <p>{session.interruption === "storage" ? text.interruptedStorage : text.interruptedBody}</p>
        </div>
      ) : (
        <h2>{recording ? text.recording : text.paused}</h2>
      )}
      <div className="recording-timer" role="timer" aria-label={text.elapsed}>
        {clock(deadline === undefined ? 0 : elapsedMs(deadline, now))}
      </div>
      {recording && <LevelMeter stream={session.microphone.stream} />}
      <p className="form-warning" role="note">
        {text.keepOpen}
      </p>
      <Uploads status={upload} announce={false} />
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

function TakeOver({ session }: { session: Session }) {
  const [confirming, setConfirming] = useState(false);
  const failure = session.microphone.state;
  return (
    <section aria-label={text.title}>
      <p>{text.takeOverHint}</p>
      {session.error !== null && (
        <p role="alert" className="form-error">
          {session.error}
        </p>
      )}
      {(failure === "denied" || failure === "missing" || failure === "unavailable") && (
        <p role="alert" className="form-error">
          {failureText[failure]}
        </p>
      )}
      <IonButton expand="block" disabled={session.busy} onClick={() => setConfirming(true)}>
        {session.busy ? text.takingOver : text.takeOver}
      </IonButton>
      <IonAlert
        isOpen={confirming}
        header={text.confirmTakeOverTitle}
        message={text.confirmTakeOverBody}
        onDidDismiss={() => setConfirming(false)}
        buttons={[
          { text: text.cancel, role: "cancel" },
          { text: text.takeOver, handler: () => void session.takeOver() },
        ]}
      />
    </section>
  );
}

/**
 * The recording controls of a meeting: the Recording Notice, the microphone test, then start, pause,
 * resume, and end, with the progress of sending the audio. A recording already under way when the screen
 * loads is shown as interrupted, or paused, with a Resume button; one under way on another device can be
 * continued here, and the device that lost it stops and says why.
 */
export function RecordingPanel({ organizationId, meeting }: { organizationId: string; meeting: Meeting }) {
  const session = useRecordingSession({ organizationId, meeting });
  const upload = useUploadStatus(meeting.id);
  const queryClient = useQueryClient();
  useIonViewWillLeave(session.leave);
  const active = session.phase !== "idle" && session.phase !== "replaced";
  const now = useNow();
  const [limitReached, setLimitReached] = useState(false);
  const ending = useRef(false);
  const deadline = meeting.recording_deadline;

  const sending = upload?.ended === true;
  const uploadStep = sending ? `${upload.finishSent}:${upload.waiting === 0}` : "none";
  const lastUploadStep = useRef(uploadStep);
  useEffect(() => {
    if (lastUploadStep.current !== uploadStep) {
      lastUploadStep.current = uploadStep;
      void queryClient.invalidateQueries({ queryKey: meetingKey(organizationId, meeting.id) });
    }
  }, [uploadStep, queryClient, organizationId, meeting.id]);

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

  if (session.phase === "replaced") {
    return (
      <section aria-label={text.title}>
        <div role="alert" className="interruption-alert">
          <h2>{text.replacedTitle}</h2>
          <p>{text.replacedBody}</p>
        </div>
      </section>
    );
  }
  if (session.finished || sending) {
    return (
      <section aria-label={text.title}>
        {limitReached && <p role="status">{text.limitReached}</p>}
        <p role="status">{upload === undefined ? text.sent : text.endedHint}</p>
        <Uploads status={upload} announce />
      </section>
    );
  }
  if (active) {
    return <Active session={session} meeting={meeting} now={now} upload={upload} />;
  }
  if (session.elsewhere) {
    return <TakeOver session={session} />;
  }
  if (meeting.status === "scheduled") {
    return <Preparation organizationId={organizationId} session={session} meeting={meeting} />;
  }
  return null;
}
