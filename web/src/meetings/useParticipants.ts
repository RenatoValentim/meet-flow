import { useQuery } from "@tanstack/react-query";
import { useApi } from "../api/ApiProvider.tsx";
import type { ParticipantList } from "./meetingsApi.ts";
import { retryOnce } from "./useMeetings.ts";

/** The people invited to a meeting. */
export function useParticipants(organizationId: string, meetingId: string) {
  const api = useApi();
  return useQuery({
    queryKey: ["participants", organizationId, meetingId],
    retry: retryOnce,
    queryFn: async () => {
      const path = `/organizations/${organizationId}/meetings/${encodeURIComponent(meetingId)}/participants`;
      return (await api.get<ParticipantList>(path)).participants;
    },
  });
}
