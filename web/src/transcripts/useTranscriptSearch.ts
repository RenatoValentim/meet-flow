import { useDeferredValue, useMemo, useState } from "react";
import { findWords, type TextRange } from "./searchText.ts";
import type { TranscriptEntry } from "./transcriptApi.ts";

/** One place where the searched words are said: the position of its entry in the Transcript and where in its text. */
export interface SearchResult extends TextRange {
  entry: number;
}

/** Searches the text already on this device, so the words are never sent anywhere. Moving past the last result returns to the first. */
export function useTranscriptSearch(entries: TranscriptEntry[]) {
  const [words, setWords] = useState("");
  const [position, setPosition] = useState(0);
  const searched = useDeferredValue(words);
  const results = useMemo(
    () => entries.flatMap(({ turn }, entry): SearchResult[] => findWords(turn?.text ?? "", searched).map((range) => ({ entry, ...range }))),
    [entries, searched],
  );
  const current = results[Math.min(position, results.length - 1)];
  return {
    words,
    searching: searched.trim() !== "",
    results,
    current,
    search: (typed: string) => {
      setWords(typed);
      setPosition(0);
    },
    move: (step: 1 | -1) => {
      if (current !== undefined) {
        setPosition((results.indexOf(current) + step + results.length) % results.length);
      }
    },
  };
}
