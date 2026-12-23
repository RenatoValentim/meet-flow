import { useEffect } from "react";
import { useSession } from "../auth/useSession.ts";
import { useRecordingQueue } from "./RecordingQueueProvider.tsx";

/** Sends again whatever a recording left on the device, as soon as a User is signed in: when the app opens, and after signing in again. */
export function ResumeUploads() {
  const queue = useRecordingQueue();
  const signedIn = Boolean(useSession().data);
  useEffect(() => {
    if (signedIn) {
      void queue.resumeAll();
    }
  }, [signedIn, queue]);
  return null;
}
