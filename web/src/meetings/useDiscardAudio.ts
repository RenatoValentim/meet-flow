import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useApi } from "../api/ApiProvider.tsx";
import { ApiError } from "../api/client.ts";
import { transcriptKey } from "../transcripts/transcriptApi.ts";
import { meetingKey, meetingsKey, type Meeting } from "./meetingsApi.ts";

/** What happens to the text when the audio is discarded. */
export type TranscriptChoice = "keep" | "erase";

const choiceRequiredCode = "transcript_choice_required";

/**
 * Erases the audio of a meeting for good and, when `choice` says so, its Transcript. `choice` is left out while there
 * is no text. When the text became ready meanwhile, nothing is erased and the Transcript is read again, so the page
 * can ask. Without a connection it fails at once.
 */
export function useDiscardAudio(organizationId: string, meetingId: string) {
  const api = useApi();
  const queryClient = useQueryClient();
  const queryKey = transcriptKey(organizationId, meetingId);
  return useMutation({
    networkMode: "always",
    mutationFn: (choice: TranscriptChoice | undefined) =>
      api.post<Meeting>(`/organizations/${organizationId}/meetings/${encodeURIComponent(meetingId)}/discard-audio`, choice === undefined ? {} : { transcript: choice }),
    onSuccess: (meeting) => {
      queryClient.setQueryData(meetingKey(organizationId, meetingId), meeting);
      void queryClient.invalidateQueries({ queryKey: meetingsKey(organizationId), exact: true });
      return queryClient.refetchQueries({ queryKey });
    },
    onError: (error) => (error instanceof ApiError && error.code === choiceRequiredCode ? queryClient.refetchQueries({ queryKey }) : undefined),
  });
}
