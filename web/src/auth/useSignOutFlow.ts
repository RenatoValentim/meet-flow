import { useCallback, useEffect, useState } from "react";
import { useUploadSummary } from "../recording/RecordingQueueProvider.tsx";
import { useSignOut } from "./useSession.ts";

export type SignOutStage = "closed" | "confirming" | "warning" | "sending";

/**
 * Signing out, with audio still on the device in mind (LOC-2). With nothing waiting it just confirms. With
 * audio waiting it warns first and offers to send it: while sending, the User is signed out as soon as the
 * server has confirmed everything, and can still cancel or leave without sending.
 */
export function useSignOutFlow() {
  const { signOut, error, pending } = useSignOut();
  const uploads = useUploadSummary();
  const [stage, setStage] = useState<SignOutStage>("closed");

  const request = useCallback(() => setStage(uploads.pending ? "warning" : "confirming"), [uploads.pending]);
  const sendFirst = useCallback(() => setStage("sending"), []);
  const cancel = useCallback(() => setStage("closed"), []);
  const dismissed = useCallback(() => setStage((current) => (current === "sending" ? current : "closed")), []);
  const leave = useCallback(async () => {
    setStage("closed");
    await signOut();
  }, [signOut]);

  useEffect(() => {
    if (stage === "sending" && !uploads.pending) {
      void signOut().then(() => setStage("closed"));
    }
  }, [stage, uploads.pending, signOut]);

  return { stage, uploads, request, sendFirst, cancel, dismissed, signOut: leave, error, pending };
}
