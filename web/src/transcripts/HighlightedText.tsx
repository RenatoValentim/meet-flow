import { useEffect, useRef, type ReactNode } from "react";
import { centreOnPage } from "./centreOnPage.ts";
import type { SearchResult } from "./useTranscriptSearch.ts";

function CurrentResult({ children }: { children: ReactNode }) {
  const mark = useRef<HTMLElement>(null);
  useEffect(() => {
    if (mark.current !== null) {
      void centreOnPage(mark.current);
    }
  }, []);
  return (
    <mark ref={mark} className="current-result" aria-current="true">
      {children}
    </mark>
  );
}

/** Text with its search results marked. The current one is brought into view when it becomes current. */
export function HighlightedText({ text, results, current }: { text: string; results: SearchResult[]; current: SearchResult | undefined }) {
  const parts: ReactNode[] = [];
  let shown = 0;
  for (const result of results) {
    const found = text.slice(result.start, result.end);
    parts.push(text.slice(shown, result.start));
    parts.push(result === current ? <CurrentResult key={result.start}>{found}</CurrentResult> : <mark key={result.start}>{found}</mark>);
    shown = result.end;
  }
  parts.push(text.slice(shown));
  return <>{parts}</>;
}
