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

const changedCode = "transcript_changed";

/**
 * Marks a revision of the Transcript as reviewed. When somebody changed it meanwhile, it is not marked and is read
 * again, so the page has the changes to check. Without a connection it fails at once.
 */
export function useReviewTranscript(organizationId: string, meetingId: string) {
  const api = useApi();
  const queryClient = useQueryClient();
  const queryKey = transcriptKey(organizationId, meetingId);
  return useMutation({
    networkMode: "always",
    mutationFn: (revision: number) => api.post<Transcript>(`${transcriptPath(organizationId, meetingId)}/review`, { revision }),
    onSuccess: (transcript) => queryClient.setQueryData(queryKey, transcript),
    onError: (error) => (error instanceof ApiError && error.code === changedCode ? queryClient.refetchQueries({ queryKey }) : undefined),
  });
}

interface SeenTurn {
  turn: number;
  /** The version of the turn the change is based on. */
  version: number;
}

/** A change to a turn. A turn given to the voice "" gets a new one, and `at` counts the characters of the first part of a split. */
export type TurnChange = SeenTurn &
  (
    | { change: "text"; text: string }
    | { change: "voice"; voice: string }
    | { change: "split"; at: number }
    | { change: "join"; next: number; next_version: number }
  );

const outdatedCodes: readonly string[] = ["turn_changed", "turns_apart", "voice_not_found"];

const isOutdated = (error: unknown): boolean => error instanceof ApiError && outdatedCodes.includes(error.code);

/**
 * Changes a turn. When somebody else changed it meanwhile, nothing is changed and the Transcript is read again, so
 * `currentVersion` and the page have what that person did. Without a connection it fails at once.
 */
export function useChangeTurn(organizationId: string, meetingId: string) {
  const api = useApi();
  const queryClient = useQueryClient();
  const queryKey = transcriptKey(organizationId, meetingId);
  const changeTurn = useMutation({
    networkMode: "always",
    mutationFn: ({ turn, change, ...body }: TurnChange) => {
      const path = `${transcriptPath(organizationId, meetingId)}/turns/${turn}/${change}`;
      return change === "text" || change === "voice" ? api.put<Transcript>(path, body) : api.post<Transcript>(path, body);
    },
    onSuccess: (transcript) => queryClient.setQueryData(queryKey, transcript),
    onError: (error) => (isOutdated(error) ? queryClient.refetchQueries({ queryKey }) : undefined),
  });
  const currentVersion = (turn: number): number | undefined =>
    queryClient.getQueryData<Transcript>(queryKey)?.entries.find((entry) => entry.turn?.number === turn)?.turn?.version;
  return { changeTurn, currentVersion };
}
