import { describe, expect, it } from "vitest";
import { FakeRecorder, FakeStream } from "../testing/fakeMedia.ts";
import { chunkMs, pickMimeType, SegmentRecorder, type RecordedChunk } from "./segmentRecorder.ts";

function setup(segment = 1, startAt = 0) {
  const recorder = new FakeRecorder();
  const chunks: RecordedChunk[] = [];
  let time = startAt;
  const segmentRecorder = new SegmentRecorder({
    stream: new FakeStream().asMediaStream(),
    segment,
    sink: { accept: (chunk) => chunks.push(chunk) },
    elapsed: () => time,
    createRecorder: () => recorder,
  });
  return { recorder, chunks, segmentRecorder, at: (ms: number) => (time = ms) };
}

describe("segment recorder", () => {
  it("asks the browser for a chunk every five seconds", () => {
    const { recorder, segmentRecorder } = setup();
    segmentRecorder.start();
    expect(chunkMs).toBe(5000);
    expect(recorder.timeslice).toBe(chunkMs);
  });

  it("hands each chunk to the sink with its number and where it starts in the recording", () => {
    const { recorder, chunks, segmentRecorder, at } = setup(2, 40_000);
    segmentRecorder.start();
    at(45_000);
    recorder.emit("a");
    at(50_000);
    recorder.emit("b");

    expect(chunks.map(({ segment, number, offsetMs, endOffsetMs }) => ({ segment, number, offsetMs, endOffsetMs }))).toEqual([
      { segment: 2, number: 1, offsetMs: 40_000, endOffsetMs: 45_000 },
      { segment: 2, number: 2, offsetMs: 45_000, endOffsetMs: 50_000 },
    ]);
    expect(chunks[0]?.mediaType).toBe("audio/webm;codecs=opus");
    expect(chunks[0]?.blob.size).toBe(1);
  });

  it("waits for the last chunk and summarises the segment when stopped", async () => {
    const { recorder, chunks, segmentRecorder, at } = setup(1, 0);
    segmentRecorder.start();
    at(5000);
    recorder.emit("a");
    at(7500);

    const summary = await segmentRecorder.stop();

    expect(summary).toEqual({ segment: 1, chunks: 2, endOffsetMs: 7500 });
    expect(chunks).toHaveLength(2);
  });

  it("does not send empty chunks and reports an empty segment as having none", async () => {
    const { recorder, chunks, segmentRecorder } = setup(3, 9000);
    segmentRecorder.start();
    recorder.ondataavailable?.({ data: new Blob([]) });
    recorder.stop = () => {
      recorder.state = "inactive";
      recorder.onstop?.();
    };

    await expect(segmentRecorder.stop()).resolves.toEqual({ segment: 3, chunks: 0, endOffsetMs: 9000 });
    expect(chunks).toHaveLength(0);
  });

  it("ignores chunks that arrive after it was stopped", async () => {
    const { recorder, chunks, segmentRecorder } = setup();
    segmentRecorder.start();
    await segmentRecorder.stop();
    recorder.emit("late");
    expect(chunks).toHaveLength(1);
  });

  it("prefers mp4, then opus in webm, then any webm", () => {
    expect(pickMimeType(() => true)).toBe("audio/mp4");
    expect(pickMimeType((type) => type !== "audio/mp4")).toBe("audio/webm;codecs=opus");
    expect(pickMimeType((type) => type === "audio/webm")).toBe("audio/webm");
    expect(pickMimeType(() => false)).toBeUndefined();
  });
});
