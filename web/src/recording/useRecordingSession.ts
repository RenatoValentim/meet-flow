import { useQueryClient } from "@tanstack/react-query";
import { useCallback, useEffect, useRef, useState } from "react";
import { useApi } from "../api/ApiProvider.tsx";
import { ApiError } from "../api/client.ts";
import { meetingKey, type Meeting } from "../meetings/meetingsApi.ts";
import { describeError, messages } from "../messages.ts";
import { MicrophoneError, openMicrophone as openBrowserMicrophone, stopMicrophone, type MicrophoneFailure } from "./microphone.ts";
import { finishBody, recordingPath, type StartedRecording } from "./recordingApi.ts";
import { RecordingUnsupportedError, SegmentRecorder, type ChunkSink, type RecorderFactory, type SegmentSummary } from "./segmentRecorder.ts";

const unauthorized = 401;

export type MicrophoneState = "off" | "opening" | "ready" | MicrophoneFailure;
export type RecordingPhase = "idle" | "recording" | "paused" | "ending";

export interface RecordingSessionOptions {
  organizationId: string;
  meeting: Meeting;
  sink: ChunkSink;
  openMicrophone?: () => Promise<MediaStream>;
  createRecorder?: RecorderFactory;
  now?: () => number;
}

/**
 * Drives one recording from this device: the microphone test, then start, pause, resume, and end
 * against the API. Every path that stops capturing (pause, end, an API refusal of the session, and the
 * screen going away) stops every microphone track.
 */
export function useRecordingSession(options: RecordingSessionOptions) {
  const { organizationId, meeting, sink, openMicrophone = openBrowserMicrophone, createRecorder, now = Date.now } = options;
  const api = useApi();
  const queryClient = useQueryClient();
  const base = recordingPath(organizationId, meeting.id);

  const [microphone, setMicrophone] = useState<{ state: MicrophoneState; stream: MediaStream | null }>({ state: "off", stream: null });
  const [phase, setPhase] = useState<RecordingPhase>("idle");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [finished, setFinished] = useState(false);

  const streamRef = useRef<MediaStream | null>(null);
  const recorderRef = useRef<SegmentRecorder | null>(null);
  const summariesRef = useRef<SegmentSummary[]>([]);
  const startedAtRef = useRef(0);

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
    (stream: MediaStream) =>
      new SegmentRecorder({
        stream,
        segment: summariesRef.current.length + 1,
        sink,
        elapsed: () => now() - startedAtRef.current,
        ...(createRecorder === undefined ? {} : { createRecorder }),
      }),
    [sink, now, createRecorder],
  );

  const beginSegment = useCallback((recorder: SegmentRecorder) => {
    recorder.start();
    recorderRef.current = recorder;
  }, []);

  const endSegment = useCallback(async () => {
    const recorder = recorderRef.current;
    recorderRef.current = null;
    if (recorder !== null) {
      summariesRef.current = [...summariesRef.current, await recorder.stop()];
    }
  }, []);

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
        setError(failure instanceof RecordingUnsupportedError ? messages.recording.unsupported : describeError(failure));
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
        summariesRef.current = [];
        const recorder = prepareSegment(stream);
        const result = await api.post<StartedRecording>(`${base}/recording`, { notice_id: noticeId, present: [] });
        startedAtRef.current = now();
        sink.started?.(result.recording_device_secret);
        beginSegment(recorder);
        setPhase("recording");
        void queryClient.invalidateQueries({ queryKey: meetingKey(organizationId, meeting.id) });
      }),
    [guarded, api, base, now, sink, prepareSegment, beginSegment, queryClient, organizationId, meeting.id],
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
          const recorder = prepareSegment(stream);
          const resumed = await api.post<Meeting>(`${base}/resume`);
          streamRef.current = stream;
          beginSegment(recorder);
          setMicrophone({ state: "ready", stream });
          setPhase("recording");
          queryClient.setQueryData(meetingKey(organizationId, meeting.id), resumed);
        } catch (failure) {
          stopMicrophone(stream);
          throw failure;
        }
      }),
    [guarded, openMicrophone, api, base, prepareSegment, beginSegment, queryClient, organizationId, meeting.id],
  );

  const end = useCallback(
    () =>
      guarded(async () => {
        setPhase("ending");
        await endSegment();
        closeMicrophone("off");
        const ended = await api.post<Meeting>(`${base}/finish`, finishBody(summariesRef.current));
        queryClient.setQueryData(meetingKey(organizationId, meeting.id), ended);
        setPhase("idle");
        setFinished(true);
      }),
    [guarded, endSegment, closeMicrophone, api, base, queryClient, organizationId, meeting.id],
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

  return { microphone, phase, busy, error, finished, testMicrophone, start, pause, resume, end, leave };
}
