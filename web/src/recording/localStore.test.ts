import { IDBFactory } from "fake-indexeddb";
import { describe, expect, it } from "vitest";
import { openLocalStore, type LocalRecording, type StoredChunk } from "./localStore.ts";

const recording: LocalRecording = {
  meetingId: "m-1",
  organizationId: "org-1",
  deviceSecret: "secret-1",
  startedAt: 1000,
  segments: [],
  ended: false,
  finishSent: false,
};

function chunk(segment: number, number: number, bytes = "audio"): StoredChunk {
  return {
    meetingId: "m-1",
    segment,
    number,
    offsetMs: number * 5000,
    endOffsetMs: (number + 1) * 5000,
    mediaType: "audio/webm",
    checksum: "abc",
    bytes: new TextEncoder().encode(bytes).buffer,
  };
}

async function newStore() {
  return openLocalStore(new IDBFactory());
}

describe("local store", () => {
  it("keeps the device secret and the recording's clock for a recording in progress", async () => {
    const store = await newStore();
    await store.begin(recording);
    expect(await store.recording("m-1")).toEqual(recording);
    expect(await store.recordings()).toEqual([recording]);
    expect(await store.recording("m-2")).toBeUndefined();
  });

  it("writes a chunk and the segment's progress together", async () => {
    const store = await newStore();
    await store.begin(recording);
    await store.saveChunk(chunk(1, 1));
    await store.saveChunk(chunk(1, 2));
    await store.saveChunk(chunk(2, 1));

    const stored = await store.recording("m-1");
    expect(stored?.segments).toEqual([
      { segment: 1, chunks: 2, endOffsetMs: 15_000 },
      { segment: 2, chunks: 1, endOffsetMs: 10_000 },
    ]);
    expect(await store.waiting("m-1")).toBe(3);
  });

  it("hands out chunks in order and forgets each one when it is deleted, leaving the progress alone", async () => {
    const store = await newStore();
    await store.begin(recording);
    await store.saveChunk(chunk(2, 1, "later"));
    await store.saveChunk(chunk(1, 2, "second"));
    await store.saveChunk(chunk(1, 1, "first"));

    const first = await store.nextChunk("m-1");
    expect([first?.segment, first?.number, first?.bytes.byteLength]).toEqual([1, 1, 5]);
    if (first === undefined) {
      throw new Error("no chunk");
    }
    await store.deleteChunk(first);

    const second = await store.nextChunk("m-1");
    expect([second?.segment, second?.number]).toEqual([1, 2]);
    expect(await store.waiting("m-1")).toBe(2);
    expect((await store.recording("m-1"))?.segments).toHaveLength(2);
  });

  it("does not mix the chunks of two recordings", async () => {
    const store = await newStore();
    await store.begin(recording);
    await store.begin({ ...recording, meetingId: "m-2" });
    await store.saveChunk({ ...chunk(1, 1), meetingId: "m-2" });

    expect(await store.waiting("m-1")).toBe(0);
    expect(await store.nextChunk("m-1")).toBeUndefined();
    expect(await store.waiting("m-2")).toBe(1);
  });

  it("marks the end and the finish as sent", async () => {
    const store = await newStore();
    await store.begin(recording);
    await store.markEnded("m-1");
    expect(await store.recording("m-1")).toMatchObject({ ended: true, finishSent: false });
    await store.markFinishSent("m-1");
    expect(await store.recording("m-1")).toMatchObject({ ended: true, finishSent: true });
  });

  it("removes a recording with its chunks", async () => {
    const store = await newStore();
    await store.begin(recording);
    await store.saveChunk(chunk(1, 1));
    await store.remove("m-1");
    expect(await store.recording("m-1")).toBeUndefined();
    expect(await store.waiting("m-1")).toBe(0);
  });

  it("clears every recording, chunk, and secret", async () => {
    const store = await newStore();
    await store.begin(recording);
    await store.begin({ ...recording, meetingId: "m-2" });
    await store.saveChunk(chunk(1, 1));
    await store.clear();
    expect(await store.recordings()).toEqual([]);
    expect(await store.waiting("m-1")).toBe(0);
  });

  it("rejects a chunk write that fails, so the caller can alert at once", async () => {
    const store = await newStore();
    await store.begin(recording);
    await expect(store.saveChunk({ ...chunk(1, 1), segment: Number.NaN })).rejects.toBeDefined();
  });
});
