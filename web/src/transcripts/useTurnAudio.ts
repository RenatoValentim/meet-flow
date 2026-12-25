import { useCallback, useEffect, useRef, useState } from "react";
import { loadSegment, type AudioFetcher } from "../meetings/audioApi.ts";
import { describeError, messages } from "../messages.ts";
import type { Turn } from "./transcriptApi.ts";

export type AudioPlace = Pick<Turn, "segment" | "segment_offset_ms">;

const msPerSecond = 1000;
const browserFetch: AudioFetcher = (input, init) => fetch(input, init);

function startAt(audio: HTMLAudioElement, place: AudioPlace): void {
  audio.currentTime = place.segment_offset_ms / msPerSecond;
  void audio.play().catch(() => undefined);
}

/**
 * Plays the recording from a place in it, through the audio element that `player` is attached to. A segment is
 * downloaded once and kept while it is the one playing. When the browser refuses to start by itself, the
 * element is left at the right place, so its own play button works.
 */
export function useTurnAudio(organizationId: string, meetingId: string, fetcher: AudioFetcher = browserFetch) {
  const player = useRef<HTMLAudioElement>(null);
  const loaded = useRef<{ segment: number; url: string } | null>(null);
  const latest = useRef(0);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const release = useCallback(() => {
    if (loaded.current !== null) {
      URL.revokeObjectURL(loaded.current.url);
      loaded.current = null;
    }
  }, []);

  useEffect(
    () => () => {
      latest.current += 1;
      release();
    },
    [release],
  );

  const playFrom = useCallback(
    async (place: AudioPlace) => {
      const audio = player.current;
      if (audio === null) {
        return;
      }
      latest.current += 1;
      const asked = latest.current;
      setError(null);
      if (loaded.current?.segment === place.segment) {
        setLoading(false);
        startAt(audio, place);
        return;
      }
      audio.pause();
      audio.removeAttribute("src");
      audio.load();
      release();
      setLoading(true);
      try {
        const blob = await loadSegment(fetcher, organizationId, meetingId, place.segment);
        if (asked !== latest.current) {
          return;
        }
        const url = URL.createObjectURL(blob);
        loaded.current = { segment: place.segment, url };
        audio.onloadedmetadata = () => startAt(audio, place);
        audio.src = url;
      } catch (failure) {
        if (asked === latest.current) {
          setError(describeError(failure));
        }
      } finally {
        if (asked === latest.current) {
          setLoading(false);
        }
      }
    },
    [fetcher, organizationId, meetingId, release],
  );

  const reportUnplayable = useCallback(() => {
    release();
    setError(messages.transcript.cannotPlay);
  }, [release]);

  return { player, loading, error, playFrom, reportUnplayable };
}
