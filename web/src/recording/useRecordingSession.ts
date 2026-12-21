import { useQueryClient } from "@tanstack/react-query";
import { useCallback, useEffect, useRef, useState } from "react";
import { useApi } from "../api/ApiProvider.tsx";
import { ApiError } from "../api/client.ts";
import { meetingKey, type Meeting } from "../meetings/meetingsApi.ts";
import { describeError, messages } from "../messages.ts";
import { MicrophoneError, openMicrophone as openBrowserMicrophone, stopMicrophone, type MicrophoneFailure } from "./microphone.ts";
import { recordingPath, type StartedRecording, type TakenOverRecording } from "./recordingApi.ts";
import { recordingLimitMs, takeoverSegment } from "./recordingClock.ts";
import { useRecordingQueue, useUploadStatus } from "./RecordingQueueProvider.tsx";
import { RecordingUnsupportedError, SegmentRecorder, type RecorderFactory } from "./segmentRecorder.ts";

const unauthorized = 401;

function describeFailure(failure: unknown): string {
  if (failure instanceof RecordingUnsupportedError) {
    return messages.recording.unsupported;
  }
  return failure instanceof LocalStorageError ? messages.recording.storageFailed : describeError(failure);
}

export type MicrophoneState = "off" | "opening" | "ready" | MicrophoneFailure;
export type RecordingPhase = "idle" | "recording" | "paused" | "interrupted" | "ending" | "replaced";

/** Why capture stopped without the User asking: the microphone went away, or the audio could not be kept on the device. */
export type Interruption = "microphone" | "storage";

/** The audio could not be written on this device. */
class LocalStorageError extends Error {
  constructor() {
    super("local_storage_failed");
    this.name = "LocalStorageError";
  }
}

export interface RecordingSessionOptions {
  organizationId: string;
  meeting: Meeting;
  openMicrophone?: () => Promise<MediaStream>;
  createRecorder?: RecorderFactory;
  now?: () => number;
}

/**
 * Drives one recording from this device: the microphone test, then start, pause, resume, and end
 * against the API, with every chunk kept in the recording queue. Every path that stops capturing (pause,
 * end, an interruption, an API refusal of the session, and the screen going away) stops every
 * microphone track. A recording that was running when the screen loaded comes back as interrupted or
 * paused, because the capture itself cannot survive a reload.
 */
export function useRecordingSession(options: RecordingSessionOptions) {
  const { organizationId, meeting, openMicrophone = openBrowserMicrophone, createRecorder, now = Date.now } = options;
  const api = useApi();
  const queryClient = useQueryClient();
  const queue = useRecordingQueue();
  const base = recordingPath(organizationId, meeting.id);

  const [microphone, setMicrophone] = useState<{ state: MicrophoneState; stream: MediaStream | null }>({ state: "off", stream: null });
  const [phase, setPhase] = useState<RecordingPhase>("idle");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [finished, setFinished] = useState(false);
  const [interruption, setInterruption] = useState<Interruption | null>(null);
  const [elsewhere, setElsewhere] = useState(false);
  const upload = useUploadStatus(meeting.id);

  const streamRef = useRef<MediaStream | null>(null);
  const recorderRef = useRef<SegmentRecorder | null>(null);
  const startedAtRef = useRef(0);
  const interruptRef = useRef<(reason: Interruption) => void>(() => undefined);

  const closeMicrophone = useCallback((state: MicrophoneState) => {
    if (streamRef.current !== null) {
      stopMicrophone(streamRef.current);
      streamRef.current = null;
    }
    setMicrophone({ state, stream: null });
  }, []);

  const adopt = useCallback((stream: MediaStream) => {
    streamRef.current = stream;
    setMicrophone({ state: "ready", stream });
  }, []);

  const prepareSegment = useCallback(
    (stream: MediaStream, segment: number) =>
      new SegmentRecorder({
        stream,
        segment,
        sink: { accept: (chunk) => queue.accept(meeting.id, chunk) },
        elapsed: () => now() - startedAtRef.current,
        onInterrupted: () => interruptRef.current("microphone"),
        onWriteFailed: () => interruptRef.current("storage"),
        ...(createRecorder === undefined ? {} : { createRecorder }),
      }),
    [queue, meeting.id, now, createRecorder],
  );

  const nextSegment = useCallback(async () => {
    const recording = await queue.recording(meeting.id);
    if (recording === undefined) {
      throw new LocalStorageError();
    }
    startedAtRef.current = recording.startedAt;
    return (recording.segments.at(-1)?.segment ?? 0) + 1;
  }, [queue, meeting.id]);

  const beginSegment = useCallback((recorder: SegmentRecorder) => {
    recorder.start();
    recorderRef.current = recorder;
  }, []);

  const endSegment = useCallback(async () => {
    const recorder = recorderRef.current;
    recorderRef.current = null;
    await recorder?.stop();
  }, []);

  const interrupt = useCallback(
    async (reason: Interruption) => {
      if (recorderRef.current === null) {
        return;
      }
      await endSegment();
      closeMicrophone("off");
      setInterruption(reason);
      setPhase("interrupted");
    },
    [endSegment, closeMicrophone],
  );

  useEffect(() => {
    interruptRef.current = (reason) => void interrupt(reason);
  }, [interrupt]);

  const guarded = useCallback(
    async (action: () => Promise<void>) => {
      setBusy(true);
      setError(null);
      try {
        await action();
      } catch (failure) {
        if (failure instanceof ApiError && failure.status === unauthorized) {
          void endSegment();
          closeMicrophone("off");
        }
        setError(describeFailure(failure));
      } finally {
        setBusy(false);
      }
    },
    [closeMicrophone, endSegment],
  );

  const testMicrophone = useCallback(async () => {
    closeMicrophone("opening");
    try {
      adopt(await openMicrophone());
    } catch (failure) {
      setMicrophone({ state: failure instanceof MicrophoneError ? failure.kind : "unavailable", stream: null });
    }
  }, [adopt, closeMicrophone, openMicrophone]);

  const start = useCallback(
    (noticeId: string) =>
      guarded(async () => {
        const stream = streamRef.current;
        if (stream === null) {
          return;
        }
        const recorder = prepareSegment(stream, 1);
        const result = await api.post<StartedRecording>(`${base}/recording`, { notice_id: noticeId, present: [] });
        startedAtRef.current = now();
        try {
          await queue.begin({
            meetingId: meeting.id,
            organizationId,
            deviceSecret: result.recording_device_secret,
            startedAt: startedAtRef.current,
          });
        } catch {
          throw new LocalStorageError();
        }
        beginSegment(recorder);
        setPhase("recording");
        void queryClient.invalidateQueries({ queryKey: meetingKey(organizationId, meeting.id) });
      }),
    [guarded, api, base, now, queue, prepareSegment, beginSegment, queryClient, organizationId, meeting.id],
  );

  const pause = useCallback(
    () =>
      guarded(async () => {
        const paused = await api.post<Meeting>(`${base}/pause`);
        await endSegment();
        closeMicrophone("off");
        setPhase("paused");
        queryClient.setQueryData(meetingKey(organizationId, meeting.id), paused);
      }),
    [guarded, api, base, endSegment, closeMicrophone, queryClient, organizationId, meeting.id],
  );

  const resume = useCallback(
    () =>
      guarded(async () => {
        let stream: MediaStream;
        try {
          stream = await openMicrophone();
        } catch (failure) {
          setMicrophone({ state: failure instanceof MicrophoneError ? failure.kind : "unavailable", stream: null });
          return;
        }
        try {
          const recorder = prepareSegment(stream, await nextSegment());
          const resumed = phase === "paused" ? await api.post<Meeting>(`${base}/resume`) : undefined;
          streamRef.current = stream;
          beginSegment(recorder);
          setMicrophone({ state: "ready", stream });
          setInterruption(null);
          setPhase("recording");
          if (resumed === undefined) {
            void queryClient.invalidateQueries({ queryKey: meetingKey(organizationId, meeting.id) });
          } else {
            queryClient.setQueryData(meetingKey(organizationId, meeting.id), resumed);
          }
        } catch (failure) {
          stopMicrophone(stream);
          throw failure;
        }
      }),
    [guarded, openMicrophone, prepareSegment, nextSegment, phase, api, base, beginSegment, queryClient, organizationId, meeting.id],
  );

  const takeOver = useCallback(
    () =>
      guarded(async () => {
        const deadline = meeting.recording_deadline;
        if (deadline === undefined) {
          return;
        }
        const startedAt = Date.parse(deadline) - recordingLimitMs;
        const first = takeoverSegment(startedAt, now());
        let stream: MediaStream | null = null;
        if (meeting.status === "recording") {
          try {
            stream = await openMicrophone();
          } catch (failure) {
            setMicrophone({ state: failure instanceof MicrophoneError ? failure.kind : "unavailable", stream: null });
            return;
          }
        }
        try {
          const recorder = stream === null ? null : prepareSegment(stream, first);
          const taken = await api.post<TakenOverRecording>(`${base}/recording-device`);
          startedAtRef.current = startedAt;
          try {
            await queue.begin({
              meetingId: meeting.id,
              organizationId,
              deviceSecret: taken.recording_device_secret,
              startedAt,
              segments: [{ segment: first - 1, chunks: 0, endOffsetMs: 0 }],
            });
          } catch {
            throw new LocalStorageError();
          }
          setElsewhere(false);
          if (recorder !== null && stream !== null) {
            streamRef.current = stream;
            beginSegment(recorder);
            setMicrophone({ state: "ready", stream });
            setPhase("recording");
          } else {
            setPhase("paused");
          }
          void queryClient.invalidateQueries({ queryKey: meetingKey(organizationId, meeting.id) });
        } catch (failure) {
          if (stream !== null) {
            stopMicrophone(stream);
          }
          throw failure;
        }
      }),
    [guarded, meeting.recording_deadline, meeting.status, meeting.id, now, openMicrophone, prepareSegment, api, base, queue, organizationId, beginSegment, queryClient],
  );

  const end = useCallback(
    () =>
      guarded(async () => {
        setPhase("ending");
        await endSegment();
        closeMicrophone("off");
        try {
          await queue.end(meeting.id);
        } catch {
          throw new LocalStorageError();
        }
        setPhase("idle");
        setInterruption(null);
        setFinished(true);
        void queryClient.invalidateQueries({ queryKey: meetingKey(organizationId, meeting.id) });
      }),
    [guarded, endSegment, closeMicrophone, queue, queryClient, organizationId, meeting.id],
  );

  const release = useCallback(() => {
    void recorderRef.current?.stop();
    recorderRef.current = null;
    if (streamRef.current !== null) {
      stopMicrophone(streamRef.current);
      streamRef.current = null;
    }
  }, []);

  useEffect(() => release, [release]);

  /** Stops every microphone track at once and leaves the session idle. For when the User leaves the screen. */
  const leave = useCallback(() => {
    release();
    setMicrophone({ state: "off", stream: null });
    setPhase("idle");
  }, [release]);

  const lost = upload?.blocked === "not_recording_device" && !upload.ended;
  useEffect(() => {
    if (!lost || phase === "replaced") {
      return;
    }
    void (async () => {
      await endSegment();
      closeMicrophone("off");
      setInterruption(null);
      setPhase("replaced");
      await queue.release(meeting.id);
    })();
  }, [lost, phase, endSegment, closeMicrophone, queue, meeting.id]);

  const status = meeting.status;
  useEffect(() => {
    if (phase !== "idle" || finished || (status !== "recording" && status !== "paused")) {
      return;
    }
    let current = true;
    void queue.recording(meeting.id).then((recording) => {
      if (!current) {
        return;
      }
      setElsewhere(recording === undefined);
      if (recording === undefined || recording.ended) {
        return;
      }
      startedAtRef.current = recording.startedAt;
      if (status === "paused") {
        setPhase("paused");
      } else {
        setInterruption("microphone");
        setPhase("interrupted");
      }
    }, () => undefined);
    return () => {
      current = false;
    };
  }, [phase, finished, status, queue, meeting.id]);

  return {
    microphone,
    phase,
    busy,
    error,
    finished,
    interruption,
    elsewhere: elsewhere && phase === "idle" && !finished && (status === "recording" || status === "paused"),
    testMicrophone,
    start,
    takeOver,
    pause,
    resume,
    end,
    leave,
  };
}
