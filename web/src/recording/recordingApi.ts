import { useQuery } from "@tanstack/react-query";
import { useApi } from "../api/ApiProvider.tsx";
import type { SegmentSummary } from "./segmentRecorder.ts";
import { retryOnce } from "../meetings/useMeetings.ts";

export interface RecordingNotice {
  id: string;
  version: number;
  source: string;
  text: string;
  published_at: string;
}

export interface StartedRecording {
  meeting_id: string;
  status: string;
  recording_device_secret: string;
}

export interface TakenOverRecording {
  meeting_id: string;
  recording_device_secret: string;
  next_segment: number;
}

export const recordingNoticeKey = (organizationId: string) => ["recording-notice", organizationId] as const;

export const recordingPath = (organizationId: string, meetingId: string) =>
  `/organizations/${organizationId}/meetings/${encodeURIComponent(meetingId)}`;

/** The Recording Notice currently in force for the Organization, which the Meeting Organizer confirms before recording. */
export function useRecordingNotice(organizationId: string, enabled: boolean) {
  const api = useApi();
  return useQuery({
    queryKey: recordingNoticeKey(organizationId),
    enabled,
    retry: retryOnce,
    staleTime: 0,
    gcTime: 0,
    queryFn: () => api.get<RecordingNotice>(`/organizations/${organizationId}/recording-notice`),
  });
}

/** The body of the request that finishes a recording: only segments that hold audio. */
export function finishBody(segments: readonly SegmentSummary[]) {
  return {
    segments: segments
      .filter((segment) => segment.chunks > 0)
      .map((segment) => ({ segment: segment.segment, chunks: segment.chunks, end_offset_ms: segment.endOffsetMs })),
  };
}
