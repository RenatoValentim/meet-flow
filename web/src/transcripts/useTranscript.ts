import { useQuery } from "@tanstack/react-query";
import { useApi } from "../api/ApiProvider.tsx";
import { retryOnce } from "../meetings/useMeetings.ts";
import { transcriptKey, type Transcript } from "./transcriptApi.ts";

const defaultPollMs = 5000;

/** The Transcript of a meeting, asked for again every `pollMs` for as long as it is being prepared. */
export function useTranscript(organizationId: string, meetingId: string, pollMs: number = defaultPollMs) {
  const api = useApi();
  return useQuery({
    queryKey: transcriptKey(organizationId, meetingId),
    retry: retryOnce,
    queryFn: () => api.get<Transcript>(`/organizations/${organizationId}/meetings/${encodeURIComponent(meetingId)}/transcript`),
    refetchInterval: (query) => (query.state.data?.status === "in_progress" ? pollMs : false),
  });
}
