import type { RecorderLike } from "../recording/segmentRecorder.ts";

export class FakeTrack {
  stopped = false;
  stop(): void {
    this.stopped = true;
  }
}

/** A microphone stream whose tracks remember whether they were stopped. */
export class FakeStream {
  readonly tracks = [new FakeTrack()];
  getTracks(): FakeTrack[] {
    return this.tracks;
  }
  get live(): boolean {
    return this.tracks.some((track) => !track.stopped);
  }
  asMediaStream(): MediaStream {
    return this as unknown as MediaStream;
  }
}

/** A `MediaRecorder` that produces chunks when the test says so, and a last one when stopped. */
export class FakeRecorder implements RecorderLike {
  state: RecorderLike["state"] = "inactive";
  mimeType = "audio/webm;codecs=opus";
  ondataavailable: RecorderLike["ondataavailable"] = null;
  onstop: RecorderLike["onstop"] = null;
  timeslice: number | null = null;

  start(timeslice: number): void {
    this.state = "recording";
    this.timeslice = timeslice;
  }

  emit(bytes: string): void {
    this.ondataavailable?.({ data: new Blob([bytes], { type: this.mimeType }) });
  }

  stop(): void {
    this.state = "inactive";
    this.emit("tail");
    this.onstop?.();
  }
}

export interface FakeMicrophone {
  streams: FakeStream[];
  open: () => Promise<MediaStream>;
}

export function fakeMicrophone(): FakeMicrophone {
  const streams: FakeStream[] = [];
  return {
    streams,
    open: () => {
      const stream = new FakeStream();
      streams.push(stream);
      return Promise.resolve(stream.asMediaStream());
    },
  };
}
