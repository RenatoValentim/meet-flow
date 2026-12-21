import type { SegmentSummary } from "./segmentRecorder.ts";

export const databaseName = "meet-flow";
const recordingsStore = "recordings";
const chunksStore = "chunks";
const highestKeyPart = Number.MAX_SAFE_INTEGER;

/** A recording that has audio or a secret on this device: what is needed to finish uploading it. */
export interface LocalRecording {
  meetingId: string;
  organizationId: string;
  deviceSecret: string;
  startedAt: number;
  segments: SegmentSummary[];
  ended: boolean;
  finishSent: boolean;
}

/**
 * One chunk of audio kept on the device until the server confirms it. The audio is stored as bytes, not as
 * a Blob: a chunk is a few seconds of audio, and some WebKit builds cannot write Blobs to IndexedDB.
 */
export interface StoredChunk {
  meetingId: string;
  segment: number;
  number: number;
  offsetMs: number;
  endOffsetMs: number;
  mediaType: string;
  checksum: string;
  bytes: ArrayBuffer;
}

export type ChunkKey = Pick<StoredChunk, "meetingId" | "segment" | "number">;

/**
 * The only audio and secrets this app keeps on the device (decision D15): the chunks the server has not
 * confirmed yet, and the device secret of a recording that is not fully uploaded. Every write resolves
 * only once the browser has committed it, and rejects when the browser could not.
 */
export interface LocalStore {
  begin(recording: LocalRecording): Promise<void>;
  recording(meetingId: string): Promise<LocalRecording | undefined>;
  recordings(): Promise<LocalRecording[]>;
  /** Writes the chunk and moves its segment's progress in one transaction. */
  saveChunk(chunk: StoredChunk): Promise<void>;
  /** The waiting chunk that comes first by segment and number. */
  nextChunk(meetingId: string): Promise<StoredChunk | undefined>;
  deleteChunk(key: ChunkKey): Promise<void>;
  waiting(meetingId: string): Promise<number>;
  markEnded(meetingId: string): Promise<void>;
  markFinishSent(meetingId: string): Promise<void>;
  remove(meetingId: string): Promise<void>;
  clear(): Promise<void>;
}

function settled(transaction: IDBTransaction): Promise<void> {
  return new Promise((resolve, reject) => {
    transaction.oncomplete = () => resolve();
    transaction.onerror = () => reject(transaction.error ?? new Error("local write failed"));
    transaction.onabort = () => reject(transaction.error ?? new Error("local write aborted"));
  });
}

function answer<T>(request: IDBRequest<T>): Promise<T> {
  return new Promise((resolve, reject) => {
    request.onsuccess = () => resolve(request.result);
    request.onerror = () => reject(request.error ?? new Error("local read failed"));
  });
}

function chunksOf(meetingId: string): IDBKeyRange {
  return IDBKeyRange.bound([meetingId, 0, 0], [meetingId, highestKeyPart, highestKeyPart]);
}

function withProgress(segments: SegmentSummary[], chunk: StoredChunk): SegmentSummary[] {
  const progress = { segment: chunk.segment, chunks: chunk.number, endOffsetMs: chunk.endOffsetMs };
  const others = segments.filter((existing) => existing.segment !== chunk.segment);
  return [...others, progress].sort((first, second) => first.segment - second.segment);
}

function open(factory: IDBFactory, name: string): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    const request = factory.open(name, 1);
    request.onupgradeneeded = () => {
      request.result.createObjectStore(recordingsStore, { keyPath: "meetingId" });
      request.result.createObjectStore(chunksStore, { keyPath: ["meetingId", "segment", "number"] });
    };
    request.onsuccess = () => resolve(request.result);
    request.onerror = () => reject(request.error ?? new Error("local storage is not available"));
  });
}

/** Opens the store in IndexedDB. Tests pass an `IDBFactory` of their own. */
export async function openLocalStore(factory: IDBFactory = indexedDB, name: string = databaseName): Promise<LocalStore> {
  const database = await open(factory, name);
  database.onversionchange = () => database.close();

  async function update(meetingId: string, change: (recording: LocalRecording) => LocalRecording): Promise<void> {
    const transaction = database.transaction(recordingsStore, "readwrite");
    const store = transaction.objectStore(recordingsStore);
    const read = store.get(meetingId);
    read.onsuccess = () => {
      const found = read.result as LocalRecording | undefined;
      if (found !== undefined) {
        store.put(change(found));
      }
    };
    await settled(transaction);
  }

  return {
    async begin(recording) {
      const transaction = database.transaction(recordingsStore, "readwrite");
      transaction.objectStore(recordingsStore).put(recording);
      await settled(transaction);
    },
    async recording(meetingId) {
      const transaction = database.transaction(recordingsStore, "readonly");
      return (await answer(transaction.objectStore(recordingsStore).get(meetingId))) as LocalRecording | undefined;
    },
    async recordings() {
      const transaction = database.transaction(recordingsStore, "readonly");
      return (await answer(transaction.objectStore(recordingsStore).getAll())) as LocalRecording[];
    },
    async saveChunk(chunk) {
      const transaction = database.transaction([recordingsStore, chunksStore], "readwrite");
      const recordings = transaction.objectStore(recordingsStore);
      transaction.objectStore(chunksStore).put(chunk);
      const read = recordings.get(chunk.meetingId);
      read.onsuccess = () => {
        const found = read.result as LocalRecording | undefined;
        if (found !== undefined) {
          recordings.put({ ...found, segments: withProgress(found.segments, chunk) });
        }
      };
      await settled(transaction);
    },
    async nextChunk(meetingId) {
      const transaction = database.transaction(chunksStore, "readonly");
      const cursor = await answer(transaction.objectStore(chunksStore).openCursor(chunksOf(meetingId)));
      return cursor === null ? undefined : (cursor.value as StoredChunk);
    },
    async deleteChunk(key) {
      const transaction = database.transaction(chunksStore, "readwrite");
      transaction.objectStore(chunksStore).delete([key.meetingId, key.segment, key.number]);
      await settled(transaction);
    },
    async waiting(meetingId) {
      const transaction = database.transaction(chunksStore, "readonly");
      return answer(transaction.objectStore(chunksStore).count(chunksOf(meetingId)));
    },
    markEnded: (meetingId) => update(meetingId, (recording) => ({ ...recording, ended: true })),
    markFinishSent: (meetingId) => update(meetingId, (recording) => ({ ...recording, finishSent: true })),
    async remove(meetingId) {
      const transaction = database.transaction([recordingsStore, chunksStore], "readwrite");
      transaction.objectStore(recordingsStore).delete(meetingId);
      transaction.objectStore(chunksStore).delete(chunksOf(meetingId));
      await settled(transaction);
    },
    async clear() {
      const transaction = database.transaction([recordingsStore, chunksStore], "readwrite");
      transaction.objectStore(recordingsStore).clear();
      transaction.objectStore(chunksStore).clear();
      await settled(transaction);
    },
  };
}

/**
 * A store that opens in the background. Until it has opened, calls wait for it; when it cannot open
 * (storage blocked, private mode), every call rejects, so a recording shows its alert instead of losing audio quietly.
 */
export function deferredLocalStore(opening: Promise<LocalStore>): LocalStore {
  return {
    begin: (recording) => opening.then((store) => store.begin(recording)),
    recording: (meetingId) => opening.then((store) => store.recording(meetingId)),
    recordings: () => opening.then((store) => store.recordings()),
    saveChunk: (chunk) => opening.then((store) => store.saveChunk(chunk)),
    nextChunk: (meetingId) => opening.then((store) => store.nextChunk(meetingId)),
    deleteChunk: (key) => opening.then((store) => store.deleteChunk(key)),
    waiting: (meetingId) => opening.then((store) => store.waiting(meetingId)),
    markEnded: (meetingId) => opening.then((store) => store.markEnded(meetingId)),
    markFinishSent: (meetingId) => opening.then((store) => store.markFinishSent(meetingId)),
    remove: (meetingId) => opening.then((store) => store.remove(meetingId)),
    clear: () => opening.then((store) => store.clear()),
  };
}
