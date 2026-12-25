import { IonButton } from "@ionic/react";
import { useState } from "react";
import { describeError, messages } from "../messages.ts";
import type { TurnPanelProps } from "./TurnEditor.tsx";
import { useChangeTurn } from "./useTranscript.ts";

const text = messages.transcript;

interface Word {
  word: string;
  /** How many characters of the turn come before it. */
  at: number;
}

function wordsOf(spoken: string): Word[] {
  return [...spoken.matchAll(/\S+/gu)].map((found) => ({ word: found[0], at: Array.from(spoken.slice(0, found.index)).length }));
}

/** Splits a turn in two before the word the person touches. */
export function TurnSplitForm({ organizationId, meetingId, turn, onChanged }: TurnPanelProps) {
  const { changeTurn } = useChangeTurn(organizationId, meetingId);
  const [picked, setPicked] = useState<{ at: number; version: number } | null>(null);
  const place = picked?.version === turn.version ? picked.at : null;
  const words = wordsOf(turn.text);
  if (words.length < 2) {
    return <p>{text.cannotSplit}</p>;
  }
  return (
    <>
      <p>{text.pickSplit}</p>
      <p className="split-words">
        {words.map(({ word, at }, index) =>
          index === 0 ? (
            <span key={at}>{word}</span>
          ) : (
            <button
              key={at}
              type="button"
              className={place !== null && at >= place ? "second-part" : undefined}
              aria-pressed={at === place}
              onClick={() => setPicked({ at, version: turn.version })}
            >
              {word}
            </button>
          ),
        )}
      </p>
      {changeTurn.isError && (
        <p role="alert" className="form-error">
          {describeError(changeTurn.error)}
        </p>
      )}
      <IonButton
        size="small"
        disabled={changeTurn.isPending || place === null}
        onClick={() => place !== null && changeTurn.mutate({ change: "split", turn: turn.number, version: turn.version, at: place }, { onSuccess: onChanged })}
      >
        {text.splitHere}
      </IonButton>
    </>
  );
}
