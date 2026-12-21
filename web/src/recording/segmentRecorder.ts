export const chunkMs = 5000;

/** The browser cannot record audio from a microphone stream. */
export class RecordingUnsupportedError extends Error {
  constructor() {
    super("recording_unsupported");
    this.name = "RecordingUnsupportedError";
  }
}

const preferredMimeTypes = ["audio/mp4", "audio/webm;codecs=opus", "audio/webm"];

/** The first audio format the browser can record, in the order the platform prefers. */
export function pickMimeType(isSupported: (mimeType: string) => boolean): string | undefined {
  return preferredMimeTypes.find(isSupported);
}

/** One piece of a segment's audio, exactly as the browser produced it. `offsetMs` and `endOffsetMs` count from the recording start. */
export interface RecordedChunk {
  segment: number;
  number: number;
  offsetMs: number;
  endOffsetMs: number;
  blob: Blob;
  mediaType: string;
}

/**
 * Where recorded chunks go. The recording screen only produces chunks; storing and uploading them is
 * the sink's job. `accept` resolves once the chunk is safe and rejects when it could not be kept.
 */
export interface ChunkSink {
  accept(chunk: RecordedChunk): Promise<void>;
}

/** What a stopped segment holds: how many chunks it produced and where its audio ends, in ms from the recording start. */
export interface SegmentSummary {
  segment: number;
  chunks: number;
  endOffsetMs: number;
}

export interface RecorderLike {
  readonly state: "inactive" | "recording" | "paused";
  readonly mimeType: string;
  ondataavailable: ((event: { data: Blob }) => void) | null;
  onstop: (() => void) | null;
  onerror: (() => void) | null;
  start(timeslice: number): void;
  stop(): void;
}

export type RecorderFactory = (stream: MediaStream) => RecorderLike;

export const browserRecorder: RecorderFactory = (stream) => {
  const mimeType = pickMimeType((candidate) => MediaRecorder.isTypeSupported(candidate));
  const recorder = new MediaRecorder(stream, mimeType === undefined ? undefined : { mimeType });
  const adapter: RecorderLike = {
    get state() {
      return recorder.state;
    },
    get mimeType() {
      return recorder.mimeType;
    },
    ondataavailable: null,
    onstop: null,
    onerror: null,
    start: (timeslice) => {
      recorder.start(timeslice);
    },
    stop: () => {
      recorder.stop();
    },
  };
  recorder.ondataavailable = (event) => adapter.ondataavailable?.(event);
  recorder.onstop = () => adapter.onstop?.();
  recorder.onerror = () => adapter.onerror?.();
  return adapter;
};

export interface SegmentRecorderOptions {
  stream: MediaStream;
  segment: number;
  sink: ChunkSink;
  elapsed: () => number;
  createRecorder?: RecorderFactory;
  /** The microphone stopped by itself: the track ended or muted, or the recorder stopped or failed. */
  onInterrupted?: () => void;
  /** A chunk could not be kept. The segment stops there, so it never has a missing chunk in the middle. */
  onWriteFailed?: (failure: unknown) => void;
}

/**
 * Records one segment: the audio between a start and a stop, from one microphone stream. After a pause
 * or an interruption the next audio is a new segment from a new recorder, because chunks only play
 * when joined in order after the first one. Chunks are handed to the sink one at a time, in order.
 */
export class SegmentRecorder {
  private readonly recorder: RecorderLike;
  private readonly options: SegmentRecorderOptions;
  private produced = 0;
  private cursor: number;
  private saved = { chunks: 0, endOffsetMs: 0 };
  private writes: Promise<void> = Promise.resolve();
  private open = false;
  private stopping = false;
  private failed = false;
  private interrupted = false;

  constructor(options: SegmentRecorderOptions) {
    this.options = options;
    try {
      this.recorder = (options.createRecorder ?? browserRecorder)(options.stream);
    } catch {
      throw new RecordingUnsupportedError();
    }
    this.cursor = options.elapsed();
    this.saved.endOffsetMs = this.cursor;
  }

  start(): void {
    this.cursor = this.options.elapsed();
    this.saved.endOffsetMs = this.cursor;
    this.open = true;
    this.recorder.ondataavailable = (event) => {
      if (!this.open || event.data.size === 0) {
        return;
      }
      const end = this.options.elapsed();
      this.produced += 1;
      const chunk: RecordedChunk = {
        segment: this.options.segment,
        number: this.produced,
        offsetMs: this.cursor,
        endOffsetMs: end,
        blob: event.data,
        mediaType: this.recorder.mimeType === "" ? event.data.type : this.recorder.mimeType,
      };
      this.cursor = end;
      this.writes = this.writes.then(() => this.write(chunk));
    };
    this.recorder.onstop = this.interrupt;
    this.recorder.onerror = this.interrupt;
    for (const track of this.options.stream.getTracks()) {
      track.addEventListener("ended", this.interrupt);
      track.addEventListener("mute", this.interrupt);
    }
    this.recorder.start(chunkMs);
  }

  /** Stops recording and resolves once the browser has delivered the last chunk and the sink has kept every one. */
  stop(): Promise<SegmentSummary> {
    return new Promise((resolve) => {
      const finish = () => {
        this.open = false;
        void this.writes.then(() =>
          resolve({ segment: this.options.segment, chunks: this.saved.chunks, endOffsetMs: this.saved.endOffsetMs }),
        );
      };
      this.stopping = true;
      if (this.recorder.state === "inactive") {
        finish();
        return;
      }
      this.recorder.onstop = finish;
      this.recorder.stop();
    });
  }

  private readonly interrupt = (): void => {
    if (!this.open || this.stopping || this.interrupted) {
      return;
    }
    this.interrupted = true;
    this.options.onInterrupted?.();
  };

  private async write(chunk: RecordedChunk): Promise<void> {
    if (this.failed) {
      return;
    }
    try {
      await this.options.sink.accept(chunk);
      this.saved = { chunks: chunk.number, endOffsetMs: chunk.endOffsetMs };
    } catch (failure) {
      this.failed = true;
      this.open = false;
      this.stopping = true;
      if (this.recorder.state !== "inactive") {
        this.recorder.stop();
      }
      this.options.onWriteFailed?.(failure);
    }
  }
}
