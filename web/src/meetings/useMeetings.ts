import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useApi } from "../api/ApiProvider.tsx";
import { ApiError } from "../api/client.ts";
import { meetingKey, meetingsKey, profileKey, type Meeting, type Profile } from "./meetingsApi.ts";

const clientErrorFloor = 400;
const serverErrorFloor = 500;

/** Tells an answer of the API that asking again does not change, such as "not found", from a failure to reach it. */
export function isDefinite(error: Error): boolean {
  return error instanceof ApiError && error.status >= clientErrorFloor && error.status < serverErrorFloor;
}

/** Retries a failure once, and not at all when the API has already given a definite answer. */
export function retryOnce(failureCount: number, error: Error): boolean {
  return failureCount < 1 && !isDefinite(error);
}

export function useMeetings(organizationId: string) {
  const api = useApi();
  return useQuery({
    queryKey: meetingsKey(organizationId),
    retry: retryOnce,
    queryFn: async () => (await api.get<{ meetings: Meeting[] }>(`/organizations/${organizationId}/meetings`)).meetings,
  });
}

export function useMeeting(organizationId: string, meetingId: string) {
  const api = useApi();
  return useQuery({
    queryKey: meetingKey(organizationId, meetingId),
    retry: retryOnce,
    queryFn: () => api.get<Meeting>(`/organizations/${organizationId}/meetings/${encodeURIComponent(meetingId)}`),
  });
}

export function useProfile(organizationId: string) {
  const api = useApi();
  return useQuery({
    queryKey: profileKey(organizationId),
    retry: retryOnce,
    queryFn: () => api.get<Profile>(`/organizations/${organizationId}/profile`),
  });
}

export interface NewMeeting {
  departmentId: string;
  title: string;
}

/** Creates a meeting with only a title: no date, empty agenda, not confidential. */
export function useCreateMeeting(organizationId: string) {
  const api = useApi();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ departmentId, title }: NewMeeting) =>
      api.post<Meeting>(`/organizations/${organizationId}/departments/${departmentId}/meetings`, {
        title,
        agenda: "",
        scheduled_at: null,
        confidential: false,
      }),
    onSuccess: (meeting) => {
      queryClient.setQueryData(meetingKey(organizationId, meeting.id), meeting);
      void queryClient.invalidateQueries({ queryKey: meetingsKey(organizationId) });
    },
  });
}
