import { describe, expect, it } from "vitest";
import { FakeRecorder, FakeStream } from "../testing/fakeMedia.ts";
import { chunkMs, pickMimeType, SegmentRecorder, type RecordedChunk } from "./segmentRecorder.ts";

function setup(segment = 1, startAt = 0, accept?: (chunk: RecordedChunk) => Promise<void>) {
  const recorder = new FakeRecorder();
  const stream = new FakeStream();
  const chunks: RecordedChunk[] = [];
  const events: string[] = [];
  let time = startAt;
  const segmentRecorder = new SegmentRecorder({
    stream: stream.asMediaStream(),
    segment,
    sink: {
      accept: (chunk) => {
        chunks.push(chunk);
        return accept === undefined ? Promise.resolve() : accept(chunk);
      },
    },
    elapsed: () => time,
    createRecorder: () => recorder,
    onInterrupted: () => events.push("interrupted"),
    onWriteFailed: () => events.push("write failed"),
  });
  return { recorder, stream, events, chunks, segmentRecorder, at: (ms: number) => (time = ms) };
}

describe("segment recorder", () => {
  it("asks the browser for a chunk every five seconds", () => {
    const { recorder, segmentRecorder } = setup();
    segmentRecorder.start();
    expect(chunkMs).toBe(5000);
    expect(recorder.timeslice).toBe(chunkMs);
  });

  it("hands each chunk to the sink with its number and where it starts in the recording", async () => {
    const { recorder, chunks, segmentRecorder, at } = setup(2, 40_000);
    segmentRecorder.start();
    at(45_000);
    recorder.emit("a");
    at(50_000);
    recorder.emit("b");
    await segmentRecorder.stop();

    expect(chunks.slice(0, 2).map(({ segment, number, offsetMs, endOffsetMs }) => ({ segment, number, offsetMs, endOffsetMs }))).toEqual([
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

  it("hands over chunks one at a time, each after the last one was kept", async () => {
    const order: string[] = [];
    const { recorder, segmentRecorder } = setup(1, 0, async (chunk) => {
      order.push(`start ${chunk.number}`);
      await Promise.resolve();
      order.push(`end ${chunk.number}`);
    });
    segmentRecorder.start();
    recorder.emit("a");
    recorder.emit("b");

    await segmentRecorder.stop();

    expect(order).toEqual(["start 1", "end 1", "start 2", "end 2", "start 3", "end 3"]);
  });

  it("stops at the first chunk that cannot be kept, says so, and counts only the chunks before it", async () => {
    const { recorder, events, chunks, segmentRecorder, at } = setup(1, 0, (chunk) =>
      chunk.number === 2 ? Promise.reject(new Error("full")) : Promise.resolve(),
    );
    segmentRecorder.start();
    at(5000);
    recorder.emit("a");
    at(10_000);
    recorder.emit("b");
    at(15_000);
    recorder.emit("c");

    const summary = await segmentRecorder.stop();

    expect(events).toEqual(["write failed"]);
    expect(recorder.state).toBe("inactive");
    expect(chunks.map((chunk) => chunk.number)).toEqual([1, 2]);
    expect(summary).toEqual({ segment: 1, chunks: 1, endOffsetMs: 5000 });
  });

  it.each(["ended", "mute"])("reports an interruption once when the microphone track %s", async (event) => {
    const { stream, events, segmentRecorder } = setup();
    segmentRecorder.start();

    stream.tracks[0]?.fire(event);
    stream.tracks[0]?.fire("ended");

    expect(events).toEqual(["interrupted"]);
    await segmentRecorder.stop();
  });

  it("reports an interruption when the browser stops recording by itself, and still keeps the last chunk", async () => {
    const { recorder, events, chunks, segmentRecorder } = setup();
    segmentRecorder.start();

    recorder.stopByItself();

    expect(events).toEqual(["interrupted"]);
    await expect(segmentRecorder.stop()).resolves.toMatchObject({ chunks: 1 });
    expect(chunks).toHaveLength(1);
  });

  it("does not call a stop it asked for an interruption", async () => {
    const { events, segmentRecorder } = setup();
    segmentRecorder.start();
    await segmentRecorder.stop();
    expect(events).toEqual([]);
  });

  it("prefers mp4, then opus in webm, then any webm", () => {
    expect(pickMimeType(() => true)).toBe("audio/mp4");
    expect(pickMimeType((type) => type !== "audio/mp4")).toBe("audio/webm;codecs=opus");
    expect(pickMimeType((type) => type === "audio/webm")).toBe("audio/webm");
    expect(pickMimeType(() => false)).toBeUndefined();
  });
});
