export type TranscriptStatus = "unavailable" | "in_progress" | "ready" | "failed";

export interface Turn {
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

export interface Transcript {
  status: TranscriptStatus;
  voices_need_checking: boolean;
  entries: TranscriptEntry[];
}

export const transcriptKey = (organizationId: string, meetingId: string) => ["transcripts", organizationId, meetingId] as const;
