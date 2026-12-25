import { clock } from "../meetings/meetingText.ts";
import { messages } from "../messages.ts";
import type { TranscriptEntry, Turn } from "./transcriptApi.ts";
import type { CorrectionPlace } from "./TurnEditor.tsx";
import { TurnItem } from "./TurnItem.tsx";
import type { SearchResult } from "./useTranscriptSearch.ts";

const none: SearchResult[] = [];

function groupByEntry(results: SearchResult[]): Map<number, SearchResult[]> {
  const byEntry = new Map<number, SearchResult[]>();
  for (const result of results) {
    byEntry.set(result.entry, [...(byEntry.get(result.entry) ?? []), result]);
  }
  return byEntry;
}

function joinableAfter(turn: Turn, following: TranscriptEntry | undefined): Turn | undefined {
  return following?.turn?.segment === turn.segment ? following.turn : undefined;
}

interface TurnListProps {
  entries: TranscriptEntry[];
  speakerOf: (voice: string) => string;
  results: SearchResult[];
  current: SearchResult | undefined;
  correction: CorrectionPlace | undefined;
  onListen?: (entry: TranscriptEntry, turn: Turn) => void;
}

/**
 * The turns and gaps of a Transcript in time order, with search results marked. With `onListen`, each turn is a
 * button that plays it, and with `correction` it can be corrected.
 */
export function TurnList({ entries, speakerOf, results, current, correction, onListen }: TurnListProps) {
  const byEntry = groupByEntry(results);
  return (
    <ol className="turn-list">
      {entries.map((entry, index) =>
        entry.turn === undefined ? (
          <li key={`gap-${entry.start_ms}`} className="turn-gap">
            {`${messages.transcript.gap} ${clock(entry.start_ms)} a ${clock(entry.end_ms)}`}
          </li>
        ) : (
          <TurnItem
            key={entry.turn.number}
            entry={entry}
            turn={entry.turn}
            speaker={speakerOf(entry.turn.voice)}
            speakerOf={speakerOf}
            next={joinableAfter(entry.turn, entries[index + 1])}
            results={byEntry.get(index) ?? none}
            current={current}
            correction={correction}
            onListen={onListen}
          />
        ),
      )}
    </ol>
  );
}
