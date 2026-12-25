import { useState } from "react";
import { clock } from "../meetings/meetingText.ts";
import { messages } from "../messages.ts";
import { HighlightedText } from "./HighlightedText.tsx";
import type { TranscriptEntry, Turn } from "./transcriptApi.ts";
import { TurnEditor, type CorrectionPlace } from "./TurnEditor.tsx";
import type { SearchResult } from "./useTranscriptSearch.ts";

const text = messages.transcript;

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
      {turn.version > 0 && <span className="turn-mark">{text.corrected}</span>}
    </>
  );
}

interface TurnItemProps extends TurnTextProps {
  onListen: ((entry: TranscriptEntry, turn: Turn) => void) | undefined;
  correction: CorrectionPlace | undefined;
  next: Turn | undefined;
  speakerOf: (voice: string) => string;
}

/** One turn: a button that plays it with `onListen`, and one that opens its corrections with `correction`. */
export function TurnItem({ onListen, correction, next, speakerOf, ...shown }: TurnItemProps) {
  const { entry, turn, speaker } = shown;
  const [correcting, setCorrecting] = useState(false);
  const label = `${text.correct} ${speaker}, ${clock(entry.start_ms)}`;
  return (
    <li className="turn">
      {onListen === undefined ? (
        <div className="turn-body">
          <TurnText {...shown} />
        </div>
      ) : (
        <button type="button" className="turn-body" onClick={() => onListen(entry, turn)}>
          <TurnText {...shown} />
        </button>
      )}
      {correction !== undefined && (
        <button type="button" className="turn-correct" aria-label={correcting ? undefined : label} aria-expanded={correcting} onClick={() => setCorrecting(!correcting)}>
          {correcting ? text.closeCorrection : text.correct}
        </button>
      )}
      {correction !== undefined && correcting && (
        <TurnEditor
          {...correction}
          label={label}
          turn={turn}
          next={next}
          speakerOf={speakerOf}
          canListen={onListen !== undefined}
          onChanged={() => setCorrecting(false)}
        />
      )}
    </li>
  );
}
