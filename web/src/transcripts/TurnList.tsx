import { clock } from "../meetings/meetingText.ts";
import { messages } from "../messages.ts";
import { HighlightedText } from "./HighlightedText.tsx";
import type { TranscriptEntry, Turn } from "./transcriptApi.ts";
import type { SearchResult } from "./useTranscriptSearch.ts";

const text = messages.transcript;

const none: SearchResult[] = [];

interface TurnTextProps {
  entry: TranscriptEntry;
  turn: Turn;
  speaker: string;
  results: SearchResult[];
  current: SearchResult | undefined;
}

function TurnText({ entry, turn, speaker, results, current }: TurnTextProps) {
  return (
    <>
      <span className="turn-heading">
        <strong>{speaker}</strong> <time>{clock(entry.start_ms)}</time>
      </span>
      {turn.overlapping && <span className="turn-mark">{text.overlapping}</span>}
      {turn.unintelligible && <span className="turn-mark">{text.unintelligible}</span>}
      {turn.text !== "" && (
        <span className="turn-text">
          <HighlightedText text={turn.text} results={results} current={current} />
        </span>
      )}
    </>
  );
}

function groupByEntry(results: SearchResult[]): Map<number, SearchResult[]> {
  const byEntry = new Map<number, SearchResult[]>();
  for (const result of results) {
    byEntry.set(result.entry, [...(byEntry.get(result.entry) ?? []), result]);
  }
  return byEntry;
}

interface TurnListProps {
  entries: TranscriptEntry[];
  speakerOf: (voice: string) => string;
  results: SearchResult[];
  current: SearchResult | undefined;
  onListen?: (entry: TranscriptEntry, turn: Turn) => void;
}

/** The turns and gaps of a Transcript in time order, with search results marked. With `onListen`, each turn is a button that plays it. */
export function TurnList({ entries, speakerOf, results, current, onListen }: TurnListProps) {
  const byEntry = groupByEntry(results);
  return (
    <ol className="turn-list">
      {entries.map((entry, index) => {
        const turn = entry.turn;
        if (turn === undefined) {
          return (
            <li key={index} className="turn-gap">
              {`${text.gap} ${clock(entry.start_ms)} a ${clock(entry.end_ms)}`}
            </li>
          );
        }
        return (
          <li key={index} className="turn">
            {onListen === undefined ? (
              <div className="turn-body">
                <TurnText entry={entry} turn={turn} speaker={speakerOf(turn.voice)} results={byEntry.get(index) ?? none} current={current} />
              </div>
            ) : (
              <button type="button" className="turn-body" onClick={() => onListen(entry, turn)}>
                <TurnText entry={entry} turn={turn} speaker={speakerOf(turn.voice)} results={byEntry.get(index) ?? none} current={current} />
              </button>
            )}
          </li>
        );
      })}
    </ol>
  );
}
