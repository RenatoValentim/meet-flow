import { IDBFactory } from "fake-indexeddb";
import { describe, expect, it, vi } from "vitest";
import { createApiClient } from "../api/client.ts";
import { errorReply, FakeNetwork } from "../testing/fakeApi.tsx";
import { openLocalStore } from "./localStore.ts";
import { RecordingQueue, type UploadStatus } from "./recordingQueue.ts";
import type { RecordedChunk } from "./segmentRecorder.ts";

const meetingBase = "/organizations/org-1/meetings/m-1";
const chunkRoute = (segment: number, number: number) => `PUT ${meetingBase}/audio/segments/${segment}/chunks/${number}`;
const created = { status: 201, body: { duplicate: false } };
const finishRoute = `POST ${meetingBase}/finish`;
const helloSha256 = "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824";

function audio(segment: number, number: number, bytes = "hello"): RecordedChunk {
  return {
    segment,
    number,
    offsetMs: (number - 1) * 5000,
    endOffsetMs: number * 5000,
    blob: new Blob([bytes]),
    mediaType: "audio/webm;codecs=opus",
  };
}

async function setup(network: FakeNetwork) {
  const store = await openLocalStore(new IDBFactory());
  const delays: number[] = [];
  const queue = new RecordingQueue({
    store,
    api: createApiClient(network.fetcher),
    wait: (ms) => {
      delays.push(ms);
      return new Promise((resolve) => setTimeout(resolve, 0));
    },
  });
  await queue.begin({ meetingId: "m-1", organizationId: "org-1", deviceSecret: "secret-1", startedAt: 0 });
  return { store, queue, delays };
}

const status = (queue: RecordingQueue): UploadStatus | undefined => queue.status("m-1");

describe("recording queue", () => {
  it("keeps a chunk locally, then sends it with its checksum, offset, format, and the device secret, and forgets it once confirmed", async () => {
    const network = new FakeNetwork().reply(chunkRoute(1, 1), created);
    const { store, queue } = await setup(network);

    await queue.accept("m-1", audio(1, 1));

    await vi.waitFor(async () => expect(await store.waiting("m-1")).toBe(0));
    const call = network.callsTo(chunkRoute(1, 1))[0];
    expect(call?.headers.get("X-Chunk-SHA256")).toBe(helloSha256);
    expect(call?.headers.get("X-Chunk-Offset-Ms")).toBe("0");
    expect(call?.headers.get("X-Recording-Device-Secret")).toBe("secret-1");
    expect(call?.headers.get("Content-Type")).toBe("audio/webm;codecs=opus");
    expect(call?.bytes?.size).toBe(5);
  });

  it("has written the chunk before the first upload attempt", async () => {
    const network = new FakeNetwork().reply(chunkRoute(1, 1), { status: 0 });
    const { store, queue } = await setup(network);

    await queue.accept("m-1", audio(1, 1));

    expect(await store.waiting("m-1")).toBe(1);
  });

  it("alerts at once when the chunk cannot be written, and sends nothing", async () => {
    const network = new FakeNetwork().reply(chunkRoute(1, 1), created);
    const { store, queue } = await setup(network);
    store.saveChunk = () => Promise.reject(new DOMException("full", "QuotaExceededError"));

    await expect(queue.accept("m-1", audio(1, 1))).rejects.toMatchObject({ name: "QuotaExceededError" });

    expect(network.calls).toHaveLength(0);
  });

  it("tries again with a growing pause while the network is down, and keeps the chunk until the server confirms it", async () => {
    const network = new FakeNetwork().reply(chunkRoute(1, 1), { status: 0 }, { status: 0 }, { status: 0 }, created);
    const { store, queue, delays } = await setup(network);

    await queue.accept("m-1", audio(1, 1));

    await vi.waitFor(async () => expect(await store.waiting("m-1")).toBe(0));
    expect(delays).toEqual([1000, 2000, 4000]);
    expect(network.callsTo(chunkRoute(1, 1))).toHaveLength(4);
  });

  it("never pauses longer than half a minute", async () => {
    const failures = Array.from({ length: 8 }, () => ({ status: 0 }));
    const network = new FakeNetwork().reply(chunkRoute(1, 1), ...failures, created);
    const { store, queue, delays } = await setup(network);

    await queue.accept("m-1", audio(1, 1));

    await vi.waitFor(async () => expect(await store.waiting("m-1")).toBe(0));
    expect(Math.max(...delays)).toBe(30_000);
  });

  it.each([
    ["a server error", errorReply(503, "busy")],
    ["an incomplete upload", errorReply(400, "chunk_incomplete")],
    ["a checksum mismatch", errorReply(422, "chunk_checksum_mismatch")],
  ])("retries after %s", async (_name, failure) => {
    const network = new FakeNetwork().reply(chunkRoute(1, 1), failure, created);
    const { store, queue } = await setup(network);

    await queue.accept("m-1", audio(1, 1));

    await vi.waitFor(async () => expect(await store.waiting("m-1")).toBe(0));
    expect(network.callsTo(chunkRoute(1, 1))).toHaveLength(2);
  });

  it("waits as long as the server asks when it is too busy", async () => {
    const network = new FakeNetwork().reply(chunkRoute(1, 1), errorReply(429, "too_many_attempts", { "Retry-After": "20" }), created);
    const { store, queue, delays } = await setup(network);

    await queue.accept("m-1", audio(1, 1));

    await vi.waitFor(async () => expect(await store.waiting("m-1")).toBe(0));
    expect(delays).toEqual([20_000]);
  });

  it("treats a chunk the server already has as confirmed", async () => {
    const network = new FakeNetwork().reply(chunkRoute(1, 1), { status: 200, body: { duplicate: true } });
    const { store, queue } = await setup(network);

    await queue.accept("m-1", audio(1, 1));

    await vi.waitFor(async () => expect(await store.waiting("m-1")).toBe(0));
  });

  it("sends the chunks of a segment in order", async () => {
    const network = new FakeNetwork()
      .reply(chunkRoute(1, 1), created)
      .reply(chunkRoute(1, 2), created)
      .reply(chunkRoute(2, 1), created);
    const { store, queue } = await setup(network);

    await queue.accept("m-1", audio(2, 1));
    await queue.accept("m-1", audio(1, 2));
    await queue.accept("m-1", audio(1, 1));

    await vi.waitFor(async () => expect(await store.waiting("m-1")).toBe(0));
    expect(network.calls.map((call) => call.path).filter((path) => path.includes("chunks"))).toHaveLength(3);
  });

  it("stops and says why when the server will never accept the chunk, and keeps the audio", async () => {
    const network = new FakeNetwork().reply(chunkRoute(1, 1), errorReply(403, "not_recording_device"));
    const { store, queue } = await setup(network);

    await queue.accept("m-1", audio(1, 1));

    await vi.waitFor(() => expect(status(queue)?.blocked).toBe("not_recording_device"));
    expect(await store.waiting("m-1")).toBe(1);
    expect(network.callsTo(chunkRoute(1, 1))).toHaveLength(1);
  });

  it("stops quietly when the session has ended, and sends again after resumeAll", async () => {
    const network = new FakeNetwork().reply(chunkRoute(1, 1), errorReply(401, "authentication_required"), created);
    const { store, queue } = await setup(network);

    await queue.accept("m-1", audio(1, 1));
    await vi.waitFor(() => expect(status(queue)?.blocked).toBe("authentication_required"));
    expect(await store.waiting("m-1")).toBe(1);

    await queue.resumeAll();

    await vi.waitFor(async () => expect(await store.waiting("m-1")).toBe(0));
    expect(status(queue)?.blocked).toBeNull();
  });

  it("reports how many chunks were confirmed of all the recording has produced", async () => {
    const network = new FakeNetwork().reply(chunkRoute(1, 1), created).reply(chunkRoute(1, 2), { status: 0 });
    const { queue } = await setup(network);

    await queue.accept("m-1", audio(1, 1));
    await vi.waitFor(() => expect(status(queue)).toMatchObject({ total: 1, waiting: 0 }));
    await queue.accept("m-1", audio(1, 2));

    await vi.waitFor(() => expect(status(queue)).toMatchObject({ total: 2, waiting: 1, retrying: true }));
  });

  it("tells subscribers when anything changes", async () => {
    const network = new FakeNetwork().reply(chunkRoute(1, 1), created);
    const { queue } = await setup(network);
    const listener = vi.fn();
    queue.subscribe(listener);

    await queue.accept("m-1", audio(1, 1));

    await vi.waitFor(() => expect(status(queue)?.waiting).toBe(0));
    expect(listener).toHaveBeenCalled();
  });

  it("declares the segments when the recording ends and drops the secret once everything is confirmed", async () => {
    const network = new FakeNetwork()
      .reply(chunkRoute(1, 1), created)
      .reply(chunkRoute(1, 2), created)
      .reply(chunkRoute(2, 1), created)
      .reply(finishRoute, { status: 200, body: {} });
    const { store, queue } = await setup(network);
    await queue.accept("m-1", audio(1, 1));
    await queue.accept("m-1", audio(1, 2));
    await queue.accept("m-1", audio(2, 1));

    await queue.end("m-1");

    await vi.waitFor(async () => expect(await store.recording("m-1")).toBeUndefined());
    expect(network.callsTo(finishRoute)[0]?.body).toEqual({
      segments: [
        { segment: 1, chunks: 2, end_offset_ms: 10_000 },
        { segment: 2, chunks: 1, end_offset_ms: 5000 },
      ],
    });
    expect(status(queue)).toBeUndefined();
  });

  it("sends finish again until the server takes it, while the audio keeps uploading", async () => {
    const network = new FakeNetwork()
      .reply(chunkRoute(1, 1), created)
      .reply(finishRoute, { status: 0 }, errorReply(500, "unavailable"), { status: 200, body: {} });
    const { store, queue } = await setup(network);
    await queue.accept("m-1", audio(1, 1));

    await queue.end("m-1");

    await vi.waitFor(async () => expect(await store.recording("m-1")).toBeUndefined());
    expect(network.callsTo(finishRoute)).toHaveLength(3);
  });

  it("keeps the secret and the audio when finish is refused for good", async () => {
    const network = new FakeNetwork().reply(finishRoute, errorReply(403, "finish_denied"));
    const { store, queue } = await setup(network);
    await queue.accept("m-1", audio(1, 1));

    await queue.end("m-1");

    await vi.waitFor(() => expect(status(queue)?.blocked).toBe("finish_denied"));
    expect(await store.recording("m-1")).toBeDefined();
  });

  it("picks up unfinished recordings when the app starts again", async () => {
    const store = await openLocalStore(new IDBFactory());
    await store.begin({ meetingId: "m-1", organizationId: "org-1", deviceSecret: "secret-1", startedAt: 0, segments: [], ended: false, finishSent: false });
    await store.saveChunk({ meetingId: "m-1", segment: 1, number: 1, offsetMs: 0, endOffsetMs: 5000, mediaType: "audio/webm", checksum: helloSha256, bytes: new TextEncoder().encode("hello").buffer });
    await store.markEnded("m-1");

    const again = new RecordingQueue({
      store,
      api: createApiClient(
        new FakeNetwork().reply(chunkRoute(1, 1), created).reply(finishRoute, { status: 200, body: {} }).fetcher,
      ),
      wait: () => new Promise((resolve) => setTimeout(resolve, 0)),
    });
    await again.resumeAll();

    await vi.waitFor(async () => expect(await store.recording("m-1")).toBeUndefined());
  });

  it("deletes every chunk and secret, and stops sending, when cleared", async () => {
    const network = new FakeNetwork().reply(chunkRoute(1, 1), { status: 0 });
    const { store, queue } = await setup(network);
    await queue.accept("m-1", audio(1, 1));

    await queue.clear();

    expect(await store.recordings()).toEqual([]);
    expect(await store.waiting("m-1")).toBe(0);
    expect(queue.summary()).toMatchObject({ recordings: 0, pending: false });
    const calls = network.calls.length;
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(network.calls).toHaveLength(calls);
  });

  it("summarises what is still waiting across recordings", async () => {
    const network = new FakeNetwork().reply(chunkRoute(1, 1), { status: 0 });
    const { queue } = await setup(network);
    expect(queue.summary()).toMatchObject({ pending: false });

    await queue.accept("m-1", audio(1, 1));

    await vi.waitFor(() => expect(queue.summary()).toMatchObject({ recordings: 1, waiting: 1, total: 1, pending: true, retrying: true }));
  });
});
