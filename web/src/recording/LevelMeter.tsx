import { useEffect, useState } from "react";
import { messages } from "../messages.ts";
import { watchLevel } from "./levelMeter.ts";

const percent = 100;

/** A bar that follows how loud the microphone hears. */
export function LevelMeter({ stream }: { stream: MediaStream | null }) {
  const [level, setLevel] = useState(0);
  useEffect(() => {
    if (stream === null) {
      return;
    }
    const stop = watchLevel(stream, (value) => setLevel(Math.round(value * percent)));
    return () => {
      stop();
      setLevel(0);
    };
  }, [stream]);
  return (
    <div
      className="level-meter"
      role="meter"
      aria-label={messages.recording.levelLabel}
      aria-valuemin={0}
      aria-valuemax={percent}
      aria-valuenow={level}
    >
      <div className="level-meter-bar" style={{ width: `${level}%` }} />
    </div>
  );
}
