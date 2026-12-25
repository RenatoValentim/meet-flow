import { messages } from "../messages.ts";
import type { IdentifiedVoice } from "./transcriptApi.ts";

/** What a voice is called while nobody said who it is. */
export const anonymousLabel = (voice: string): string => `${messages.transcript.voice} ${voice}`;

/** What to call each voice: the name a person gave it, or "Voz A". */
export function voiceLabels(voices: IdentifiedVoice[]): (voice: string) => string {
  const names = new Map(voices.map(({ voice, name }) => [voice, name]));
  return (voice) => names.get(voice) ?? anonymousLabel(voice);
}
