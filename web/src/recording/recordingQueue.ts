import { ApiError, type ApiClient } from "../api/client.ts";
import type { LocalRecording, LocalStore, StoredChunk } from "./localStore.ts";
import { finishBody, recordingPath } from "./recordingApi.ts";
import type { RecordedChunk, SegmentSummary } from "./segmentRecorder.ts";
import { unauthorized } from "../api/httpStatus.ts";

const firstDelayMs = 1000;
const longestDelayMs = 30_000;
const tooManyRequests = 429;
const serverErrors = 500;
const sessionEnded = "authentication_required";
const retriedCodes: ReadonlySet<string> = new Set(["invalid_chunk", "chunk_incomplete", "chunk_checksum_mismatch"]);

/** Where one recording stands: how much audio it has produced, how much is still on this device, and why sending stopped. */
export interface UploadStatus {
  total: number;
  waiting: number;
  ended: boolean;
  finishSent: boolean;
  retrying: boolean;
  blocked: string | null;
}

/** What is still on this device across every recording. `pending` is true while audio or the end of a recording is unsent. */
export interface UploadSummary {
  recordings: number;
  total: number;
  waiting: number;
  pending: boolean;
  retrying: boolean;
  /** The API code of the first recording whose sending stopped for good, or null. */
  blocked: string | null;
}

export interface RecordingQueueOptions {
  store: LocalStore;
  api: ApiClient;
  wait?: (ms: number) => Promise<void>;
}

export interface RecordingStart {
  meetingId: string;
  organizationId: string;
  deviceSecret: string;
  startedAt: number;
  /** Segments the recording already has, for one taken over from another device. */
  segments?: SegmentSummary[];
}

type Verdict = { kind: "retry"; delayMs: number | null } | { kind: "blocked"; code: string };

function verdict(failure: unknown): Verdict {
  if (!(failure instanceof ApiError)) {
    return { kind: "retry", delayMs: null };
  }
  if (failure.status === unauthorized) {
    return { kind: "blocked", code: sessionEnded };
  }
  const transient =
    failure.status === 0 || failure.status === tooManyRequests || failure.status >= serverErrors || retriedCodes.has(failure.code);
  if (!transient) {
    return { kind: "blocked", code: failure.code };
  }
  return { kind: "retry", delayMs: failure.retryAfterSeconds === null ? null : failure.retryAfterSeconds * 1000 };
}

async function sha256(bytes: ArrayBuffer): Promise<string> {
  const digest = await crypto.subtle.digest("SHA-256", bytes);
  return Array.from(new Uint8Array(digest), (byte) => byte.toString(16).padStart(2, "0")).join("");
}

const idle = (ms: number) => new Promise<void>((resolve) => setTimeout(resolve, ms));

/**
 * Keeps recorded audio on the device until the server confirms it. Each chunk is written to the local
 * store before any upload (LOC-4), sent with retries and backoff, and deleted once confirmed (D15). When a
 * recording ends, its finish call is sent at once and retried too; the secret goes with the last chunk.
 */
export class RecordingQueue {
  private readonly store: LocalStore;
  private readonly api: ApiClient;
  private readonly wait: (ms: number) => Promise<void>;
  private readonly statuses = new Map<string, UploadStatus>();
  private readonly workers = new Map<string, { again: boolean }>();
  private readonly listeners = new Set<() => void>();
  private readonly notes = new Map<string, { retrying: boolean; blocked: string | null }>();
  private readonly sleepers = new Set<() => void>();
  private snapshot: UploadSummary = { recordings: 0, total: 0, waiting: 0, pending: false, retrying: false, blocked: null };
  private generation = 0;

  constructor(options: RecordingQueueOptions) {
    this.store = options.store;
    this.api = options.api;
    this.wait = options.wait ?? idle;
  }

  begin(start: RecordingStart): Promise<void> {
    return this.store.begin({ ...start, segments: start.segments ?? [], ended: false, finishSent: false }).then(() => this.refresh(start.meetingId));
  }

  recording(meetingId: string): Promise<LocalRecording | undefined> {
    return this.store.recording(meetingId);
  }

  /** Writes the chunk to the device, then starts sending. Rejects, without sending anything, when the write fails. */
  async accept(meetingId: string, chunk: RecordedChunk): Promise<void> {
    const bytes = await chunk.blob.arrayBuffer();
    await this.store.saveChunk({
      meetingId,
      segment: chunk.segment,
      number: chunk.number,
      offsetMs: chunk.offsetMs,
      endOffsetMs: chunk.endOffsetMs,
      mediaType: chunk.mediaType === "" ? chunk.blob.type : chunk.mediaType,
      checksum: await sha256(bytes),
      bytes,
    });
    await this.refresh(meetingId);
    this.kick(meetingId);
  }

  /** Declares the recording ended: the finish call and the remaining audio are sent from here on, even after a reload. */
  async end(meetingId: string): Promise<void> {
    await this.store.markEnded(meetingId);
    await this.refresh(meetingId);
    this.kick(meetingId);
  }

  /** Starts sending every recording found on the device: for when the app opens or the session returns. */
  async resumeAll(): Promise<void> {
    for (const recording of await this.store.recordings()) {
      await this.refresh(recording.meetingId);
      this.kick(recording.meetingId);
    }
  }

  /** Deletes the chunks and the secret of one recording, for audio that can no longer be sent. */
  async release(meetingId: string): Promise<void> {
    await this.store.remove(meetingId);
    this.notes.delete(meetingId);
    await this.refresh(meetingId);
  }

  /** Deletes every chunk and secret on the device and stops sending. */
  async clear(): Promise<void> {
    this.generation += 1;
    await this.store.clear();
    this.statuses.clear();
    this.publish();
  }

  /** Cuts any pause short and tries again now, for when the network comes back. */
  retryNow(): void {
    this.wake();
  }

  private wake(): void {
    for (const sleeper of this.sleepers) {
      sleeper();
    }
  }

  status(meetingId: string): UploadStatus | undefined {
    return this.statuses.get(meetingId);
  }

  summary(): UploadSummary {
    return this.snapshot;
  }

  subscribe(listener: () => void): () => void {
    this.listeners.add(listener);
    return () => this.listeners.delete(listener);
  }

  private note(meetingId: string, change: { retrying?: boolean; blocked?: string | null }): void {
    const current = this.notes.get(meetingId) ?? { retrying: false, blocked: null };
    this.notes.set(meetingId, { ...current, ...change });
  }

  private async refresh(meetingId: string): Promise<void> {
    const generation = this.generation;
    const recording = await this.store.recording(meetingId);
    const waiting = recording === undefined ? 0 : await this.store.waiting(meetingId);
    if (generation !== this.generation) {
      return;
    }
    if (recording === undefined) {
      this.statuses.delete(meetingId);
      this.notes.delete(meetingId);
    } else {
      const note = this.notes.get(meetingId) ?? { retrying: false, blocked: null };
      this.statuses.set(meetingId, {
        total: recording.segments.reduce((sum, segment) => sum + segment.chunks, 0),
        waiting,
        ended: recording.ended,
        finishSent: recording.finishSent,
        retrying: note.retrying,
        blocked: note.blocked,
      });
    }
    this.publish();
  }

  private publish(): void {
    const all = [...this.statuses.values()];
    this.snapshot = {
      recordings: all.length,
      total: all.reduce((sum, status) => sum + status.total, 0),
      waiting: all.reduce((sum, status) => sum + status.waiting, 0),
      pending: all.some((status) => status.waiting > 0 || (status.ended && !status.finishSent)),
      retrying: all.some((status) => status.retrying),
      blocked: all.find((status) => status.blocked !== null)?.blocked ?? null,
    };
    for (const listener of this.listeners) {
      listener();
    }
  }

  private kick(meetingId: string): void {
    const worker = this.workers.get(meetingId);
    if (worker !== undefined) {
      worker.again = true;
      this.wake();
      return;
    }
    const created = { again: false };
    this.workers.set(meetingId, created);
    void this.run(meetingId, created);
  }

  private async run(meetingId: string, worker: { again: boolean }): Promise<void> {
    const generation = this.generation;
    do {
      worker.again = false;
      this.note(meetingId, { blocked: null });
      await this.work(meetingId, generation);
    } while (this.asked(worker) && generation === this.generation);
    this.workers.delete(meetingId);
  }

  private asked(worker: { again: boolean }): boolean {
    return worker.again;
  }

  private async pause(ms: number): Promise<void> {
    let wakeUp: () => void = () => undefined;
    const woken = new Promise<void>((resolve) => {
      wakeUp = resolve;
    });
    this.sleepers.add(wakeUp);
    await Promise.race([this.wait(ms), woken]);
    this.sleepers.delete(wakeUp);
  }

  private async work(meetingId: string, generation: number): Promise<void> {
    let attempt = 0;
    while (generation === this.generation) {
      try {
        if (!(await this.step(meetingId))) {
          this.note(meetingId, { retrying: false });
          await this.refresh(meetingId);
          return;
        }
        attempt = 0;
        this.note(meetingId, { retrying: false });
      } catch (failure) {
        const outcome = verdict(failure);
        if (outcome.kind === "blocked") {
          this.note(meetingId, { retrying: false, blocked: outcome.code });
          await this.refresh(meetingId);
          return;
        }
        this.note(meetingId, { retrying: true });
        await this.refresh(meetingId);
        await this.pause(outcome.delayMs ?? Math.min(longestDelayMs, firstDelayMs * 2 ** attempt));
        attempt += 1;
        continue;
      }
      await this.refresh(meetingId);
    }
  }

  /** Does the next piece of work for a recording. Returns false when there is nothing left to do for now. */
  private async step(meetingId: string): Promise<boolean> {
    const recording = await this.store.recording(meetingId);
    if (recording === undefined) {
      return false;
    }
    if (recording.ended && !recording.finishSent) {
      await this.api.post(`${recordingPath(recording.organizationId, meetingId)}/finish`, finishBody(recording.segments));
      await this.store.markFinishSent(meetingId);
      return true;
    }
    const chunk = await this.store.nextChunk(meetingId);
    if (chunk === undefined) {
      if (recording.ended) {
        await this.store.remove(meetingId);
      }
      return false;
    }
    await this.send(recording, chunk);
    await this.store.deleteChunk(chunk);
    return true;
  }

  private send(recording: LocalRecording, chunk: StoredChunk): Promise<unknown> {
    const path = `${recordingPath(recording.organizationId, chunk.meetingId)}/audio/segments/${chunk.segment}/chunks/${chunk.number}`;
    return this.api.put(path, new Blob([chunk.bytes], { type: chunk.mediaType }), {
      headers: {
        "Content-Type": chunk.mediaType,
        "X-Chunk-SHA256": chunk.checksum,
        "X-Chunk-Offset-Ms": String(chunk.offsetMs),
        "X-Recording-Device-Secret": recording.deviceSecret,
      },
    });
  }
}
