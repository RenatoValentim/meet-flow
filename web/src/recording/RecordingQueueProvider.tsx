import { createContext, useContext, useEffect, useState, useSyncExternalStore, type ReactNode } from "react";
import { useApi } from "../api/ApiProvider.tsx";
import { deferredLocalStore, openLocalStore } from "./localStore.ts";
import { RecordingQueue, type UploadStatus, type UploadSummary } from "./recordingQueue.ts";

const QueueContext = createContext<RecordingQueue | null>(null);

/** Supplies the recording queue to the components below it. Tests pass a queue over a fake store and network. */
export function RecordingQueueProvider({ queue, children }: { queue: RecordingQueue; children: ReactNode }) {
  return <QueueContext.Provider value={queue}>{children}</QueueContext.Provider>;
}

/** The app's queue over this browser's IndexedDB. It sends again whenever the network comes back. */
export function BrowserRecordingQueueProvider({ children }: { children: ReactNode }) {
  const api = useApi();
  const [queue] = useState(() => new RecordingQueue({ api, store: deferredLocalStore(openLocalStore()) }));
  useEffect(() => {
    const retry = () => queue.retryNow();
    window.addEventListener("online", retry);
    return () => window.removeEventListener("online", retry);
  }, [queue]);
  return <RecordingQueueProvider queue={queue}>{children}</RecordingQueueProvider>;
}

export function useRecordingQueue(): RecordingQueue {
  const queue = useContext(QueueContext);
  if (queue === null) {
    throw new Error("useRecordingQueue needs a RecordingQueueProvider");
  }
  return queue;
}

/** What is still on this device across every recording. */
export function useUploadSummary(): UploadSummary {
  const queue = useRecordingQueue();
  return useSyncExternalStore(
    (listener) => queue.subscribe(listener),
    () => queue.summary(),
  );
}

/** Where one recording's upload stands, or undefined when nothing of it is left on this device. */
export function useUploadStatus(meetingId: string): UploadStatus | undefined {
  const queue = useRecordingQueue();
  return useSyncExternalStore(
    (listener) => queue.subscribe(listener),
    () => queue.status(meetingId),
  );
}
