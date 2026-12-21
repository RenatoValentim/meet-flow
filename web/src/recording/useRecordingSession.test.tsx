import { act, renderHook, waitFor } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { errorReply, FakeNetwork, providersFor, chunkStored } from "../testing/fakeApi.tsx";
import { FakeRecorder, fakeMicrophone } from "../testing/fakeMedia.ts";
import type { Meeting } from "../meetings/meetingsApi.ts";
import { MicrophoneError } from "./microphone.ts";
import type { LocalStore } from "./localStore.ts";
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
const recordingMeeting: Meeting = { ...meeting, status: "recording", recording_deadline: "2026-12-20T13:30:00Z" };
const pausedMeeting: Meeting = { ...recordingMeeting, status: "paused" };
const chunkRoute = (segment: number, number: number) => `PUT ${base}/audio/segments/${segment}/chunks/${number}`;

function acceptingAudio(network: FakeNetwork): FakeNetwork {
  for (const segment of [1, 2, 3]) {
    for (const number of [1, 2, 3]) {
      network.reply(chunkRoute(segment, number), chunkStored);
    }
  }
  return network;
}

interface Setup {
  openMicrophone?: () => Promise<MediaStream>;
  meeting?: Meeting;
  store?: LocalStore;
}

function setup(network: FakeNetwork, options: Setup = {}) {
  const microphone = fakeMicrophone();
  const recorders: FakeRecorder[] = [];
  const { Providers, store } = providersFor(acceptingAudio(network), options.store);
  const rendered = renderHook(
    () =>
      useRecordingSession({
        organizationId: "org-1",
        meeting: options.meeting ?? meeting,
        openMicrophone: options.openMicrophone ?? microphone.open,
        createRecorder: () => {
          const recorder = new FakeRecorder();
          recorders.push(recorder);
          return recorder;
        },
      }),
    { wrapper: Providers },
  );
  return { ...rendered, microphone, recorders, store, network };
}

const chunkPaths = (network: FakeNetwork) =>
  network.calls.filter((call) => call.method === "PUT").map((call) => call.path.replace(`${base}/audio/segments/`, ""));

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
    const harness = setup(new FakeNetwork(), { openMicrophone: open });

    await act(() => harness.result.current.testMicrophone());
    expect(harness.result.current.microphone.state).toBe(state);

    await act(() => harness.result.current.testMicrophone());
    expect(harness.result.current.microphone.state).toBe("ready");
  });

  it("confirms the notice, starts the recording, and keeps the device secret on the device", async () => {
    const network = new FakeNetwork().reply(`POST ${base}/recording`, { status: 201, body: started });
    const harness = setup(network);

    await startRecording(harness);

    expect(network.callsTo(`POST ${base}/recording`)[0]?.body).toEqual({ notice_id: "notice-1", present: [] });
    expect(await harness.store.recording("m-1")).toMatchObject({ deviceSecret: "secret-1", organizationId: "org-1", ended: false });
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
    await act(() => harness.result.current.pause());

    await waitFor(() => expect(chunkPaths(network)).toEqual(["1/chunks/1", "1/chunks/2", "2/chunks/1", "2/chunks/2"]));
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
    const harness = setup(network, {
      openMicrophone: () => {
        attempts += 1;
        return attempts === 1 ? microphone.open() : Promise.reject(new MicrophoneError("denied"));
      },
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

  it("ends the recording: stops the microphone, declares the chunks of every segment, and keeps sending", async () => {
    const network = new FakeNetwork()
      .reply(`POST ${base}/recording`, { status: 201, body: started })
      .reply(`POST ${base}/finish`, { status: 200, body: { ...meeting, status: "uploading" } });
    const harness = setup(network);
    await startRecording(harness);
    harness.recorders[0]?.emit("a");

    await act(() => harness.result.current.end());

    expect(harness.microphone.streams.every((stream) => !stream.live)).toBe(true);
    expect(harness.result.current.phase).toBe("idle");
    expect(harness.result.current.finished).toBe(true);
    await waitFor(() => expect(network.callsTo(`POST ${base}/finish`)).toHaveLength(1));
    expect(network.callsTo(`POST ${base}/finish`)[0]?.body).toEqual({
      segments: [{ segment: 1, chunks: 2, end_offset_ms: expect.any(Number) as number }],
    });
    await waitFor(async () => expect(await harness.store.recording("m-1")).toBeUndefined());
    expect(chunkPaths(network)).toEqual(["1/chunks/1", "1/chunks/2"]);
  });

  it("ends the recording at once when the network is down, and sends it when the network returns", async () => {
    const network = new FakeNetwork()
      .reply(`POST ${base}/recording`, { status: 201, body: started })
      .reply(`POST ${base}/finish`, { status: 0 }, { status: 0 }, { status: 200, body: { ...meeting, status: "uploading" } });
    const harness = setup(network);
    await startRecording(harness);

    await act(() => harness.result.current.end());

    expect(harness.result.current.finished).toBe(true);
    expect(harness.result.current.error).toBeNull();
    await waitFor(() => expect(network.callsTo(`POST ${base}/finish`)).toHaveLength(3));
    await waitFor(async () => expect(await harness.store.recording("m-1")).toBeUndefined());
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

  it("shows an interrupted capture when the microphone stops by itself, keeps what was recorded, and leaves the API alone", async () => {
    const network = new FakeNetwork().reply(`POST ${base}/recording`, { status: 201, body: started });
    const harness = setup(network);
    await startRecording(harness);

    act(() => {
      harness.recorders[0]?.stopByItself();
    });

    await waitFor(() => expect(harness.result.current.phase).toBe("interrupted"));
    expect(harness.result.current.interruption).toBe("microphone");
    expect(harness.microphone.streams.every((stream) => !stream.live)).toBe(true);
    await waitFor(() => expect(chunkPaths(network)).toEqual(["1/chunks/1"]));
    expect(network.callsTo(`POST ${base}/pause`)).toHaveLength(0);
  });

  it("shows an interruption when the microphone track ends", async () => {
    const network = new FakeNetwork().reply(`POST ${base}/recording`, { status: 201, body: started });
    const harness = setup(network);
    await startRecording(harness);

    act(() => {
      harness.microphone.streams[0]?.tracks[0]?.fire("ended");
    });

    await waitFor(() => expect(harness.result.current.phase).toBe("interrupted"));
  });

  it("resumes an interrupted capture as a new segment without calling the API, and ends it from there", async () => {
    const network = new FakeNetwork()
      .reply(`POST ${base}/recording`, { status: 201, body: started })
      .reply(`POST ${base}/finish`, { status: 200, body: { ...meeting, status: "uploading" } });
    const harness = setup(network);
    await startRecording(harness);
    act(() => {
      harness.recorders[0]?.stopByItself();
    });
    await waitFor(() => expect(harness.result.current.phase).toBe("interrupted"));

    await act(() => harness.result.current.resume());

    expect(harness.result.current.phase).toBe("recording");
    expect(harness.result.current.interruption).toBeNull();
    expect(harness.microphone.streams[1]?.live).toBe(true);
    expect(network.callsTo(`POST ${base}/resume`)).toHaveLength(0);
    harness.recorders[1]?.emit("b");

    await act(() => harness.result.current.end());

    await waitFor(() => expect(network.callsTo(`POST ${base}/finish`)).toHaveLength(1));
    expect(network.callsTo(`POST ${base}/finish`)[0]?.body).toEqual({
      segments: [
        { segment: 1, chunks: 1, end_offset_ms: expect.any(Number) as number },
        { segment: 2, chunks: 2, end_offset_ms: expect.any(Number) as number },
      ],
    });
  });

  it("stops capturing at once and says so when a chunk cannot be written on the device", async () => {
    const network = new FakeNetwork().reply(`POST ${base}/recording`, { status: 201, body: started });
    const harness = setup(network);
    await startRecording(harness);
    harness.store.saveChunk = () => Promise.reject(new DOMException("full", "QuotaExceededError"));

    act(() => {
      harness.recorders[0]?.emit("a");
    });

    await waitFor(() => expect(harness.result.current.phase).toBe("interrupted"));
    expect(harness.result.current.interruption).toBe("storage");
    expect(harness.microphone.streams.every((stream) => !stream.live)).toBe(true);
  });

  it("does not start when the device secret cannot be written, and says why", async () => {
    const network = new FakeNetwork().reply(`POST ${base}/recording`, { status: 201, body: started });
    const harness = setup(network);
    await act(() => harness.result.current.testMicrophone());
    harness.store.begin = () => Promise.reject(new DOMException("full", "QuotaExceededError"));

    await act(() => harness.result.current.start("notice-1"));

    expect(harness.result.current.phase).toBe("idle");
    expect(harness.result.current.error).toContain("guardar o áudio neste aparelho");
  });

  describe("when the screen loads with a recording already under way", () => {
    async function withLocalRecording(ended = false) {
      const { openLocalStore } = await import("./localStore.ts");
      const { IDBFactory } = await import("fake-indexeddb");
      const store = await openLocalStore(new IDBFactory());
      await store.begin({
        meetingId: "m-1",
        organizationId: "org-1",
        deviceSecret: "secret-1",
        startedAt: 1000,
        segments: [{ segment: 1, chunks: 2, endOffsetMs: 11_000 }],
        ended,
        finishSent: false,
      });
      return store;
    }

    it("shows a reloaded recording as interrupted, and resumes it as the next segment", async () => {
      const store = await withLocalRecording();
      const network = new FakeNetwork();
      const harness = setup(network, { meeting: recordingMeeting, store });

      await waitFor(() => expect(harness.result.current.phase).toBe("interrupted"));
      await act(() => harness.result.current.resume());
      harness.recorders[0]?.emit("a");

      await waitFor(() => expect(chunkPaths(network)).toContain("2/chunks/1"));
    });

    it("shows a reloaded recording that was paused as paused, and resumes it through the API", async () => {
      const store = await withLocalRecording();
      const network = new FakeNetwork().reply(`POST ${base}/resume`, { status: 200, body: recordingMeeting });
      const harness = setup(network, { meeting: pausedMeeting, store });

      await waitFor(() => expect(harness.result.current.phase).toBe("paused"));
      await act(() => harness.result.current.resume());

      expect(network.callsTo(`POST ${base}/resume`)).toHaveLength(1);
      expect(harness.result.current.phase).toBe("recording");
    });

    it("does not offer to resume a recording that was already ended", async () => {
      const store = await withLocalRecording(true);
      const harness = setup(new FakeNetwork(), { meeting: recordingMeeting, store });

      await act(() => Promise.resolve());

      expect(harness.result.current.phase).toBe("idle");
    });

    it("has nothing to resume when this device holds no recording of the meeting", async () => {
      const harness = setup(new FakeNetwork(), { meeting: recordingMeeting });

      await act(() => Promise.resolve());

      expect(harness.result.current.phase).toBe("idle");
    });
  });

  describe("continuing a recording on this device", () => {
    const takeOverRoute = `POST ${base}/recording-device`;
    const taken = {
      status: 200,
      body: { meeting_id: "m-1", recording_device_secret: "secret-2", next_segment: 4 },
    };
    const startedAtOfDeadline =
      Date.parse("2026-12-20T13:30:00Z") - 90 * 60_000;

    it("offers the takeover only when the meeting is under way and this device holds no secret", async () => {
      const recording = setup(new FakeNetwork(), { meeting: recordingMeeting });
      await waitFor(() =>
        expect(recording.result.current.elsewhere).toBe(true),
      );
      const paused = setup(new FakeNetwork(), { meeting: pausedMeeting });
      await waitFor(() => expect(paused.result.current.elsewhere).toBe(true));
      const scheduled = setup(new FakeNetwork());
      await act(() => Promise.resolve());
      expect(scheduled.result.current.elsewhere).toBe(false);
    });

    it("does not offer the takeover to the device that holds the secret", async () => {
      const { openLocalStore } = await import("./localStore.ts");
      const { IDBFactory } = await import("fake-indexeddb");
      const store = await openLocalStore(new IDBFactory());
      await store.begin({
        meetingId: "m-1",
        organizationId: "org-1",
        deviceSecret: "s",
        startedAt: 1,
        segments: [],
        ended: false,
        finishSent: false,
      });
      const harness = setup(new FakeNetwork(), {
        meeting: recordingMeeting,
        store,
      });

      await waitFor(() =>
        expect(harness.result.current.phase).toBe("interrupted"),
      );

      expect(harness.result.current.elsewhere).toBe(false);
    });

    it("takes the recording over, keeps the new secret, and records and uploads from a segment of its own", async () => {
      const network = new FakeNetwork().reply(takeOverRoute, taken);
      const harness = setup(network, { meeting: recordingMeeting });
      await waitFor(() => expect(harness.result.current.elsewhere).toBe(true));

      await act(() => harness.result.current.takeOver());

      expect(network.callsTo(takeOverRoute)).toHaveLength(1);
      expect(harness.result.current.phase).toBe("recording");
      expect(harness.result.current.elsewhere).toBe(false);
      const local = await harness.store.recording("m-1");
      expect(local).toMatchObject({
        deviceSecret: "secret-2",
        startedAt: startedAtOfDeadline,
      });
      harness.recorders[0]?.emit("a");
      await waitFor(() =>
        expect(network.calls.some((call) => call.method === "PUT")).toBe(true),
      );
      const put = network.calls.find((call) => call.method === "PUT");
      expect(put?.headers.get("X-Recording-Device-Secret")).toBe("secret-2");
      expect(put?.path).toContain("/segments/4/chunks/1");
    });

    it("takes a paused recording over without recording, and resumes it on a segment of its own", async () => {
      const network = new FakeNetwork()
        .reply(takeOverRoute, taken)
        .reply(`POST ${base}/resume`, { status: 200, body: recordingMeeting });
      const harness = setup(network, { meeting: pausedMeeting });
      await waitFor(() => expect(harness.result.current.elsewhere).toBe(true));

      await act(() => harness.result.current.takeOver());

      expect(harness.result.current.phase).toBe("paused");
      expect(harness.microphone.streams).toHaveLength(0);
      await act(() => harness.result.current.resume());
      harness.recorders[0]?.emit("a");
      await waitFor(() =>
        expect(network.calls.some((call) => call.method === "PUT")).toBe(true),
      );
      expect(
        network.calls.find((call) => call.method === "PUT")?.path,
      ).toContain("/segments/4/chunks/1");
    });

    it("says why the takeover was refused, and leaves the microphone off", async () => {
      const network = new FakeNetwork().reply(
        takeOverRoute,
        errorReply(403, "take_over_denied"),
      );
      const harness = setup(network, { meeting: recordingMeeting });
      await waitFor(() => expect(harness.result.current.elsewhere).toBe(true));

      await act(() => harness.result.current.takeOver());

      expect(harness.result.current.phase).toBe("idle");
      expect(harness.result.current.error).toContain("organiza");
      expect(harness.microphone.streams.every((stream) => !stream.live)).toBe(
        true,
      );
      expect(await harness.store.recording("m-1")).toBeUndefined();
    });

    it("stops recording and drops the audio it cannot send when another device takes the recording over", async () => {
      const network = new FakeNetwork().reply(`POST ${base}/recording`, {
        status: 201,
        body: started,
      });
      for (const segment of [1, 2, 3]) {
        network.reply(
          chunkRoute(segment, 1),
          errorReply(403, "not_recording_device"),
        );
      }
      const harness = setup(network);
      await startRecording(harness);

      harness.recorders[0]?.emit("a");

      await waitFor(() =>
        expect(harness.result.current.phase).toBe("replaced"),
      );
      expect(harness.microphone.streams.every((stream) => !stream.live)).toBe(
        true,
      );
      expect(harness.recorders[0]?.state).toBe("inactive");
      await waitFor(async () =>
        expect(await harness.store.recording("m-1")).toBeUndefined(),
      );
    });
  });
});
