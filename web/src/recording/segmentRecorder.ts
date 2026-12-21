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
 * the sink's job. `started` receives the device secret, which the API shows once, when a recording starts.
 */
export interface ChunkSink {
  started?(deviceSecret: string): void;
  accept(chunk: RecordedChunk): void;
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
    start: (timeslice) => {
      recorder.start(timeslice);
    },
    stop: () => {
      recorder.stop();
    },
  };
  recorder.ondataavailable = (event) => adapter.ondataavailable?.(event);
  recorder.onstop = () => adapter.onstop?.();
  return adapter;
};

export interface SegmentRecorderOptions {
  stream: MediaStream;
  segment: number;
  sink: Pick<ChunkSink, "accept">;
  elapsed: () => number;
  createRecorder?: RecorderFactory;
}

/**
 * Records one segment: the audio between a start and a stop, from one microphone stream. After a pause
 * or an interruption the next audio is a new segment from a new recorder, because chunks only play
 * when joined in order after the first one.
 */
export class SegmentRecorder {
  private readonly recorder: RecorderLike;
  private readonly options: SegmentRecorderOptions;
  private count = 0;
  private cursor: number;
  private open = false;

  constructor(options: SegmentRecorderOptions) {
    this.options = options;
    try {
      this.recorder = (options.createRecorder ?? browserRecorder)(options.stream);
    } catch {
      throw new RecordingUnsupportedError();
    }
    this.cursor = options.elapsed();
  }

  start(): void {
    this.cursor = this.options.elapsed();
    this.open = true;
    this.recorder.ondataavailable = (event) => {
      if (!this.open || event.data.size === 0) {
        return;
      }
      const end = this.options.elapsed();
      this.count += 1;
      this.options.sink.accept({
        segment: this.options.segment,
        number: this.count,
        offsetMs: this.cursor,
        endOffsetMs: end,
        blob: event.data,
        mediaType: this.recorder.mimeType === "" ? event.data.type : this.recorder.mimeType,
      });
      this.cursor = end;
    };
    this.recorder.start(chunkMs);
  }

  /** Stops recording and resolves once the browser has delivered the last chunk. */
  stop(): Promise<SegmentSummary> {
    return new Promise((resolve) => {
      const finish = () => {
        this.open = false;
        resolve({ segment: this.options.segment, chunks: this.count, endOffsetMs: this.cursor });
      };
      if (this.recorder.state === "inactive") {
        finish();
        return;
      }
      this.recorder.onstop = finish;
      this.recorder.stop();
    });
  }
}
