import { useState } from "react";
import { clock } from "../meetings/meetingText.ts";
import { messages } from "../messages.ts";
import type { Transcript, TranscriptEntry } from "./transcriptApi.ts";
import { anonymousLabel } from "./voiceLabel.ts";
import { VoiceNameForm } from "./VoiceNameForm.tsx";

const text = messages.transcript;

function firstWords(entries: TranscriptEntry[], voice: string): string {
  const spoken = entries.filter(({ turn }) => turn?.voice === voice);
  const heard = spoken.find(({ turn }) => turn?.text !== "") ?? spoken[0];
  return heard === undefined ? "" : `${clock(heard.start_ms)} ${heard.turn?.text ?? ""}`;
}

interface VoiceListProps {
  organizationId: string;
  meetingId: string;
  transcript: Transcript;
}

/** The voices of a Transcript for a person who may name them, each with its first words to tell who it is. */
export function VoiceList({ organizationId, meetingId, transcript }: VoiceListProps) {
  const [open, setOpen] = useState<string | null>(null);
  return (
    <section aria-labelledby="voices-title">
      <h3 id="voices-title">{text.voicesTitle}</h3>
      <p>{text.voicesHint}</p>
      <ul className="voice-list">
        {transcript.voices.map((voice) => (
          <li key={voice.voice}>
            <button type="button" className="voice" aria-expanded={open === voice.voice} onClick={() => setOpen(open === voice.voice ? null : voice.voice)}>
              <span className="turn-heading">
                <strong>{anonymousLabel(voice.voice)}</strong> <span>{voice.name ?? text.unidentified}</span>
              </span>
              <span className="voice-first-words">{firstWords(transcript.entries, voice.voice)}</span>
            </button>
            {open === voice.voice && (
              <VoiceNameForm organizationId={organizationId} meetingId={meetingId} voice={voice} onClose={() => setOpen(null)} />
            )}
          </li>
        ))}
      </ul>
    </section>
  );
}
