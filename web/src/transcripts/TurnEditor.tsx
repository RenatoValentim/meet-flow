import { useState, type ComponentType } from "react";
import { messages } from "../messages.ts";
import type { IdentifiedVoice, Turn } from "./transcriptApi.ts";
import { TurnJoinForm } from "./TurnJoinForm.tsx";
import { TurnSplitForm } from "./TurnSplitForm.tsx";
import { TurnTextForm } from "./TurnTextForm.tsx";
import { TurnVoiceForm } from "./TurnVoiceForm.tsx";

const text = messages.transcript;

/** The Transcript a correction belongs to. */
export interface CorrectionPlace {
  organizationId: string;
  meetingId: string;
  voices: IdentifiedVoice[];
}

/** What each way to correct a turn needs. `next` is the turn that can be joined to it. */
export interface TurnPanelProps extends CorrectionPlace {
  turn: Turn;
  next: Turn | undefined;
  speakerOf: (voice: string) => string;
  canListen: boolean;
  onChanged: () => void;
}

const panels: readonly { name: string; Panel: ComponentType<TurnPanelProps> }[] = [
  { name: text.changeText, Panel: TurnTextForm },
  { name: text.changeVoice, Panel: TurnVoiceForm },
  { name: text.split, Panel: TurnSplitForm },
  { name: text.join, Panel: TurnJoinForm },
];

/** Corrects a turn: its text, who said it, or where it starts and ends. Moving between them keeps what was typed. */
export function TurnEditor({ label, ...props }: TurnPanelProps & { label: string }) {
  const [open, setOpen] = useState<string>(text.changeText);
  return (
    <div className="turn-form" role="group" aria-label={label}>
      <div className="turn-tabs">
        {panels.map(({ name }) => (
          <button key={name} type="button" aria-pressed={name === open} onClick={() => setOpen(name)}>
            {name}
          </button>
        ))}
      </div>
      {panels.map(({ name, Panel }) => (
        <div key={name} hidden={name !== open}>
          {(name === open || name === text.changeText) && <Panel {...props} />}
        </div>
      ))}
    </div>
  );
}
