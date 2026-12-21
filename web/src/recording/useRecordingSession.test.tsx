import { act, renderHook, waitFor } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { errorReply, FakeNetwork, providersFor } from "../testing/fakeApi.tsx";
import { FakeRecorder, fakeMicrophone } from "../testing/fakeMedia.ts";
import type { Meeting } from "../meetings/meetingsApi.ts";
import { MicrophoneError } from "./microphone.ts";
import type { RecordedChunk } from "./segmentRecorder.ts";
import { useRecordingSession } from "./useRecordingSession.ts";

const base = "/organizations/org-1/meetings/m-1";
const meeting: Meeting = {
  id: "m-1",
  department_id: "d-1",
  title: "Planejamento",
  agenda: "",
  scheduled_at: null,
  time_zone: "America/Sao_Paulo",
  status: "scheduled",
  confidential: false,
  audio_state: null,
  audio_expires_at: null,
};
const started = { meeting_id: "m-1", status: "recording", recording_device_secret: "secret-1" };
const recordingMeeting = { ...meeting, status: "recording", recording_deadline: "2026-12-20T13:30:00Z" };

function setup(network: FakeNetwork, openMicrophone?: () => Promise<MediaStream>) {
  const microphone = fakeMicrophone();
  const recorders: FakeRecorder[] = [];
  const chunks: RecordedChunk[] = [];
  const secrets: string[] = [];
  const { Providers } = providersFor(network);
  const rendered = renderHook(
    () =>
      useRecordingSession({
        organizationId: "org-1",
        meeting,
        sink: { started: (secret) => secrets.push(secret), accept: (chunk) => chunks.push(chunk) },
        openMicrophone: openMicrophone ?? microphone.open,
        createRecorder: () => {
          const recorder = new FakeRecorder();
          recorders.push(recorder);
          return recorder;
        },
      }),
    { wrapper: Providers },
  );
  return { ...rendered, microphone, recorders, chunks, secrets };
}

async function startRecording(harness: ReturnType<typeof setup>) {
  await act(() => harness.result.current.testMicrophone());
  await act(() => harness.result.current.start("notice-1"));
}

describe("recording session", () => {
  it("opens the microphone for a test and keeps it ready", async () => {
    const harness = setup(new FakeNetwork());
    await act(() => harness.result.current.testMicrophone());
    expect(harness.result.current.microphone).toMatchObject({ state: "ready" });
    expect(harness.microphone.streams[0]?.live).toBe(true);
  });

  it.each([
    ["denied", "denied"],
    ["missing", "missing"],
  ] as const)("reports a %s microphone and lets the User try again", async (kind, state) => {
    let attempts = 0;
    const microphone = fakeMicrophone();
    const open = () => {
      attempts += 1;
      return attempts === 1 ? Promise.reject(new MicrophoneError(kind)) : microphone.open();
    };
    const harness = setup(new FakeNetwork(), open);

    await act(() => harness.result.current.testMicrophone());
    expect(harness.result.current.microphone.state).toBe(state);

    await act(() => harness.result.current.testMicrophone());
    expect(harness.result.current.microphone.state).toBe("ready");
  });

  it("confirms the notice, starts the recording, and sends the device secret to the sink", async () => {
    const network = new FakeNetwork().reply(`POST ${base}/recording`, { status: 201, body: started });
    const harness = setup(network);

    await startRecording(harness);

    expect(network.callsTo(`POST ${base}/recording`)[0]?.body).toEqual({ notice_id: "notice-1", present: [] });
    expect(harness.secrets).toEqual(["secret-1"]);
    expect(harness.result.current.phase).toBe("recording");
    expect(harness.recorders).toHaveLength(1);
    expect(harness.recorders[0]?.state).toBe("recording");
  });

  it("does not start without a tested microphone", async () => {
    const network = new FakeNetwork().reply(`POST ${base}/recording`, { status: 201, body: started });
    const harness = setup(network);
    await act(() => harness.result.current.start("notice-1"));
    expect(network.calls).toHaveLength(0);
    expect(harness.result.current.phase).toBe("idle");
  });

  it("does not tell the API a recording started when the browser cannot record", async () => {
    const network = new FakeNetwork().reply(`POST ${base}/recording`, { status: 201, body: started });
    const microphone = fakeMicrophone();
    const { Providers } = providersFor(network);
    const { result } = renderHook(
      () =>
        useRecordingSession({
          organizationId: "org-1",
          meeting,
          sink: { accept: () => undefined },
          openMicrophone: microphone.open,
          createRecorder: () => {
            throw new Error("NotSupportedError");
          },
        }),
      { wrapper: Providers },
    );
    await act(() => result.current.testMicrophone());

    await act(() => result.current.start("notice-1"));

    expect(network.calls).toHaveLength(0);
    expect(result.current.phase).toBe("idle");
    expect(result.current.error).toContain("não consegue gravar");
  });

  it("says why a start was refused and keeps the microphone ready", async () => {
    const network = new FakeNetwork().reply(`POST ${base}/recording`, errorReply(403, "start_denied"));
    const harness = setup(network);

    await startRecording(harness);

    expect(harness.result.current.phase).toBe("idle");
    expect(harness.result.current.error).toContain("organiza");
    expect(harness.microphone.streams[0]?.live).toBe(true);
  });

  it("stops every microphone track when paused, and records the next audio as a new segment after resuming", async () => {
    const network = new FakeNetwork()
      .reply(`POST ${base}/recording`, { status: 201, body: started })
      .reply(`POST ${base}/pause`, { status: 200, body: { ...recordingMeeting, status: "paused" } })
      .reply(`POST ${base}/resume`, { status: 200, body: recordingMeeting });
    const harness = setup(network);
    await startRecording(harness);
    harness.recorders[0]?.emit("a");

    await act(() => harness.result.current.pause());

    expect(harness.result.current.phase).toBe("paused");
    expect(harness.microphone.streams.every((stream) => !stream.live)).toBe(true);
    expect(harness.result.current.microphone.state).toBe("off");

    await act(() => harness.result.current.resume());

    expect(harness.result.current.phase).toBe("recording");
    expect(harness.microphone.streams).toHaveLength(2);
    expect(harness.microphone.streams[1]?.live).toBe(true);
    harness.recorders[1]?.emit("b");
    expect(harness.chunks.map((chunk) => [chunk.segment, chunk.number])).toEqual([
      [1, 1],
      [1, 2],
      [2, 1],
    ]);
  });

  it("keeps recording and says so when the pause cannot be made", async () => {
    const network = new FakeNetwork()
      .reply(`POST ${base}/recording`, { status: 201, body: started })
      .reply(`POST ${base}/pause`, errorReply(409, "meeting_not_recording"));
    const harness = setup(network);
    await startRecording(harness);

    await act(() => harness.result.current.pause());

    expect(harness.result.current.phase).toBe("recording");
    expect(harness.result.current.error).not.toBeNull();
    expect(harness.microphone.streams[0]?.live).toBe(true);
  });

  it("keeps the recording paused and the microphone off when resuming is not allowed to listen", async () => {
    const network = new FakeNetwork()
      .reply(`POST ${base}/recording`, { status: 201, body: started })
      .reply(`POST ${base}/pause`, { status: 200, body: { ...recordingMeeting, status: "paused" } });
    const microphone = fakeMicrophone();
    let attempts = 0;
    const harness = setup(network, () => {
      attempts += 1;
      return attempts === 1 ? microphone.open() : Promise.reject(new MicrophoneError("denied"));
    });
    await startRecording(harness);
    await act(() => harness.result.current.pause());

    await act(() => harness.result.current.resume());

    expect(harness.result.current.phase).toBe("paused");
    expect(harness.result.current.microphone.state).toBe("denied");
    expect(network.callsTo(`POST ${base}/resume`)).toHaveLength(0);
  });

  it("stops the microphone again when the API refuses to resume", async () => {
    const network = new FakeNetwork()
      .reply(`POST ${base}/recording`, { status: 201, body: started })
      .reply(`POST ${base}/pause`, { status: 200, body: { ...recordingMeeting, status: "paused" } })
      .reply(`POST ${base}/resume`, errorReply(403, "resume_denied"));
    const harness = setup(network);
    await startRecording(harness);
    await act(() => harness.result.current.pause());

    await act(() => harness.result.current.resume());

    expect(harness.result.current.phase).toBe("paused");
    expect(harness.microphone.streams.every((stream) => !stream.live)).toBe(true);
  });

  it("ends the recording: stops the microphone and declares the chunks of every segment", async () => {
    const network = new FakeNetwork()
      .reply(`POST ${base}/recording`, { status: 201, body: started })
      .reply(`POST ${base}/finish`, { status: 200, body: { ...meeting, status: "uploading" } });
    const harness = setup(network);
    await startRecording(harness);
    harness.recorders[0]?.emit("a");

    await act(() => harness.result.current.end());

    expect(harness.microphone.streams.every((stream) => !stream.live)).toBe(true);
    expect(network.callsTo(`POST ${base}/finish`)[0]?.body).toEqual({
      segments: [{ segment: 1, chunks: 2, end_offset_ms: expect.any(Number) as number }],
    });
    expect(harness.result.current.phase).toBe("idle");
    expect(harness.result.current.finished).toBe(true);
  });

  it("stops the microphone even when the end cannot be reported, and lets the User try again", async () => {
    const network = new FakeNetwork()
      .reply(`POST ${base}/recording`, { status: 201, body: started })
      .reply(`POST ${base}/finish`, errorReply(500, "unavailable"), { status: 200, body: { ...meeting, status: "uploading" } });
    const harness = setup(network);
    await startRecording(harness);

    await act(() => harness.result.current.end());

    expect(harness.microphone.streams.every((stream) => !stream.live)).toBe(true);
    expect(harness.result.current.phase).toBe("ending");
    expect(harness.result.current.error).not.toBeNull();

    await act(() => harness.result.current.end());

    await waitFor(() => expect(harness.result.current.finished).toBe(true));
    expect(network.callsTo(`POST ${base}/finish`)).toHaveLength(2);
  });

  it("stops every microphone track when the screen goes away", async () => {
    const network = new FakeNetwork().reply(`POST ${base}/recording`, { status: 201, body: started });
    const harness = setup(network);
    await startRecording(harness);

    harness.unmount();

    expect(harness.microphone.streams.every((stream) => !stream.live)).toBe(true);
    expect(harness.recorders[0]?.state).toBe("inactive");
  });

  it("stops every microphone track and goes idle when the User leaves the screen while it stays mounted", async () => {
    const network = new FakeNetwork().reply(`POST ${base}/recording`, { status: 201, body: started });
    const harness = setup(network);
    await startRecording(harness);

    act(() => harness.result.current.leave());

    expect(harness.microphone.streams.every((stream) => !stream.live)).toBe(true);
    expect(harness.recorders[0]?.state).toBe("inactive");
    expect(harness.result.current.phase).toBe("idle");
    expect(harness.result.current.microphone.state).toBe("off");
  });

  it("stops the microphone test when the screen goes away", async () => {
    const harness = setup(new FakeNetwork());
    await act(() => harness.result.current.testMicrophone());
    harness.unmount();
    expect(harness.microphone.streams[0]?.live).toBe(false);
  });

  it("stops every microphone track when the session has ended", async () => {
    const network = new FakeNetwork()
      .reply(`POST ${base}/recording`, { status: 201, body: started })
      .reply(`POST ${base}/pause`, errorReply(401, "authentication_required"));
    const harness = setup(network);
    await startRecording(harness);

    await act(() => harness.result.current.pause());

    expect(harness.microphone.streams.every((stream) => !stream.live)).toBe(true);
  });
});
