export type TranscriptStatus = "unavailable" | "in_progress" | "ready" | "failed";

export interface Turn {
  /** Names the turn inside its Transcript. */
  number: number;
  /** How many times its text was corrected. */
  version: number;
  voice: string;
  text: string;
  overlapping: boolean;
  unintelligible: boolean;
  segment: number;
  segment_offset_ms: number;
}

/** A turn, or a stretch of the recording with no audio (`turn` is then absent), in recording time. */
export interface TranscriptEntry {
  kind: "turn" | "gap";
  start_ms: number;
  end_ms: number;
  turn?: Turn;
}

/** A voice heard in the recording and, once a person said who it is, the name. */
export interface IdentifiedVoice {
  voice: string;
  name?: string;
}

export interface Transcript {
  status: TranscriptStatus;
  voices_need_checking: boolean;
  /** Whether this User may ask now for a failed Transcript to be made again. */
  can_retry: boolean;
  /** When this User may ask again, once the daily limit was reached. */
  retry_from?: string;
  /** Whether this User may correct a ready Transcript and name its voices. */
  can_correct: boolean;
  voices: IdentifiedVoice[];
  entries: TranscriptEntry[];
}

export const transcriptKey = (organizationId: string, meetingId: string) => ["transcripts", organizationId, meetingId] as const;
