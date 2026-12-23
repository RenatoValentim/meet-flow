import { ApiError, apiPrefix, unavailableCode, networkErrorCode } from "../api/client.ts";

export type AudioFetcher = (input: string, init: RequestInit) => Promise<Response>;

const maxSegments = 1000;

function segmentUrl(organizationId: string, meetingId: string, segment: number): string {
  return `${apiPrefix}/organizations/${organizationId}/meetings/${encodeURIComponent(meetingId)}/audio/segments/${segment}`;
}

async function failure(response: Response): Promise<ApiError> {
  try {
    const body = (await response.json()) as { error?: { code?: unknown } };
    if (typeof body.error?.code === "string") {
      return new ApiError(response.status, body.error.code);
    }
  } catch {
    return new ApiError(response.status, unavailableCode);
  }
  return new ApiError(response.status, unavailableCode);
}

async function request(fetcher: AudioFetcher, url: string, signal?: AbortSignal): Promise<Response> {
  try {
    const init: RequestInit = { credentials: "same-origin" };
    if (signal !== undefined) {
      init.signal = signal;
    }
    return await fetcher(url, init);
  } catch {
    throw new ApiError(0, networkErrorCode);
  }
}

/**
 * Counts the segments of a recording by asking for each one in turn and dropping the body as soon as the
 * answer starts. Stops at the first `segment_not_found`; any other failure is raised.
 */
export async function countSegments(
  fetcher: AudioFetcher,
  organizationId: string,
  meetingId: string,
): Promise<number> {
  for (let segment = 1; segment <= maxSegments; segment += 1) {
    const controller = new AbortController();
    const response = await request(fetcher, segmentUrl(organizationId, meetingId, segment), controller.signal);
    if (response.ok) {
      controller.abort();
      continue;
    }
    const error = await failure(response);
    if (error.code === "segment_not_found") {
      return segment - 1;
    }
    throw error;
  }
  return maxSegments;
}

/** Downloads one segment into memory so the browser can play it without range requests (iOS needs them otherwise). */
export async function loadSegment(
  fetcher: AudioFetcher,
  organizationId: string,
  meetingId: string,
  segment: number,
): Promise<Blob> {
  const response = await request(fetcher, segmentUrl(organizationId, meetingId, segment));
  if (!response.ok) {
    throw await failure(response);
  }
  return response.blob();
}
