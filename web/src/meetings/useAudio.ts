import { useQuery } from "@tanstack/react-query";
import { useCallback, useEffect, useState } from "react";
import { describeError } from "../messages.ts";
import { retryOnce } from "./useMeetings.ts";
import { countSegments, loadSegment, type AudioFetcher } from "./audioApi.ts";

const browserFetch: AudioFetcher = (input, init) => fetch(input, init);

export function useSegmentCount(organizationId: string, meetingId: string, enabled: boolean, fetcher: AudioFetcher = browserFetch) {
  return useQuery({
    queryKey: ["segments", organizationId, meetingId],
    queryFn: () => countSegments(fetcher, organizationId, meetingId),
    enabled,
    retry: retryOnce,
    gcTime: 0,
  });
}

/** Loads a segment on demand and exposes it as an object URL that is released when the player goes away. */
export function useSegmentAudio(organizationId: string, meetingId: string, segment: number, fetcher: AudioFetcher = browserFetch) {
  const [url, setUrl] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);

  useEffect(
    () => () => {
      if (url !== null) {
        URL.revokeObjectURL(url);
      }
    },
    [url],
  );

  const load = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const blob = await loadSegment(fetcher, organizationId, meetingId, segment);
      setUrl(URL.createObjectURL(blob));
    } catch (failure) {
      setError(describeError(failure));
    } finally {
      setLoading(false);
    }
  }, [fetcher, organizationId, meetingId, segment]);

  return { url, error, loading, load };
}
