import { clock } from "../meetings/meetingText.ts";
import { messages } from "../messages.ts";
import type { TranscriptEntry, Turn } from "./transcriptApi.ts";

const text = messages.transcript;

function TurnText({ entry, turn }: { entry: TranscriptEntry; turn: Turn }) {
  return (
    <>
      <span className="turn-heading">
        <strong>{`${text.voice} ${turn.voice}`}</strong> <time>{clock(entry.start_ms)}</time>
      </span>
      {turn.overlapping && <span className="turn-mark">{text.overlapping}</span>}
      {turn.unintelligible && <span className="turn-mark">{text.unintelligible}</span>}
      {turn.text !== "" && <span className="turn-text">{turn.text}</span>}
    </>
  );
}

/** The turns and gaps of a Transcript in time order. With `onListen`, each turn is a button that plays it. */
export function TurnList({ entries, onListen }: { entries: TranscriptEntry[]; onListen?: (entry: TranscriptEntry, turn: Turn) => void }) {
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
                <TurnText entry={entry} turn={turn} />
              </div>
            ) : (
              <button type="button" className="turn-body" onClick={() => onListen(entry, turn)}>
                <TurnText entry={entry} turn={turn} />
              </button>
            )}
          </li>
        );
      })}
    </ol>
  );
}
