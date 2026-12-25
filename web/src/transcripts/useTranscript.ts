import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useApi } from "../api/ApiProvider.tsx";
import { ApiError } from "../api/client.ts";
import { retryOnce } from "../meetings/useMeetings.ts";
import { transcriptKey, type Transcript } from "./transcriptApi.ts";

const defaultPollMs = 5000;

const transcriptPath = (organizationId: string, meetingId: string) =>
  `/organizations/${organizationId}/meetings/${encodeURIComponent(meetingId)}/transcript`;

/** The Transcript of a meeting, asked for again every `pollMs` for as long as it is being prepared. */
export function useTranscript(organizationId: string, meetingId: string, pollMs: number = defaultPollMs) {
  const api = useApi();
  return useQuery({
    queryKey: transcriptKey(organizationId, meetingId),
    retry: retryOnce,
    queryFn: () => api.get<Transcript>(transcriptPath(organizationId, meetingId)),
    refetchInterval: (query) => (query.state.data?.status === "in_progress" ? pollMs : false),
  });
}

/** Asks for a failed Transcript to be made again. A refusal reads the Transcript again, so the page shows why.
 * Without a connection it fails at once instead of waiting for one, so the User is told. */
export function useRetryTranscript(organizationId: string, meetingId: string) {
  const api = useApi();
  const queryClient = useQueryClient();
  const queryKey = transcriptKey(organizationId, meetingId);
  return useMutation({
    networkMode: "always",
    mutationFn: () => api.post<Transcript>(`${transcriptPath(organizationId, meetingId)}/retry`),
    onSuccess: (transcript) => queryClient.setQueryData(queryKey, transcript),
    onError: () => void queryClient.invalidateQueries({ queryKey }),
  });
}

export interface VoiceName {
  voice: string;
  /** Who the voice is, or null to take the name back. */
  name: string | null;
}

/** Says who a voice is, in all its turns, or takes that back. Without a connection it fails at once. */
export function useNameVoice(organizationId: string, meetingId: string) {
  const api = useApi();
  const queryClient = useQueryClient();
  return useMutation({
    networkMode: "always",
    mutationFn: ({ voice, name }: VoiceName) => {
      const path = `${transcriptPath(organizationId, meetingId)}/voices/${encodeURIComponent(voice)}/name`;
      return name === null ? api.delete<Transcript>(path) : api.put<Transcript>(path, { name });
    },
    onSuccess: (transcript) => queryClient.setQueryData(transcriptKey(organizationId, meetingId), transcript),
  });
}

export interface TurnCorrection {
  turn: number;
  /** The version of the turn the new text is based on. */
  version: number;
  text: string;
}

/** Whether somebody else corrected the turn after the version a correction was based on. */
export const isOutdated = (error: unknown): boolean => error instanceof ApiError && error.code === "turn_changed";

/**
 * Replaces the text of a turn. When somebody else corrected it meanwhile, nothing is replaced and the Transcript
 * is read again, so `currentVersion` and the page have the text of that person. Without a connection it fails at
 * once.
 */
export function useCorrectTurn(organizationId: string, meetingId: string) {
  const api = useApi();
  const queryClient = useQueryClient();
  const queryKey = transcriptKey(organizationId, meetingId);
  const correct = useMutation({
    networkMode: "always",
    mutationFn: ({ turn, version, text }: TurnCorrection) =>
      api.put<Transcript>(`${transcriptPath(organizationId, meetingId)}/turns/${turn}/text`, { text, version }),
    onSuccess: (transcript) => queryClient.setQueryData(queryKey, transcript),
    onError: (error) => (isOutdated(error) ? queryClient.refetchQueries({ queryKey }) : undefined),
  });
  const currentVersion = (turn: number): number | undefined =>
    queryClient.getQueryData<Transcript>(queryKey)?.entries.find((entry) => entry.turn?.number === turn)?.turn?.version;
  return { correct, currentVersion };
}
