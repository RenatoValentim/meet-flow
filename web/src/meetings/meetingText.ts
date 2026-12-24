import { messages } from "../messages.ts";
import type { AudioState, Meeting, MeetingStatus, RecordingGap } from "./meetingsApi.ts";

const text = messages.meetings;
const msPerSecond = 1000;
const secondsPerMinute = 60;
const minutesPerHour = 60;

export function statusLabel(status: MeetingStatus): string {
  return text.statuses[status];
}

export function audioLabel(state: AudioState | null): string {
  return text.audioStates[state ?? "none"];
}

const pad = (value: number) => String(value).padStart(2, "0");

/** Elapsed recording time as `h:mm:ss` or `m:ss`. */
export function clock(milliseconds: number): string {
  const total = Math.floor(milliseconds / msPerSecond);
  const seconds = total % secondsPerMinute;
  const minutes = Math.floor(total / secondsPerMinute) % minutesPerHour;
  const hours = Math.floor(total / (secondsPerMinute * minutesPerHour));
  return hours > 0 ? `${hours}:${pad(minutes)}:${pad(seconds)}` : `${minutes}:${pad(seconds)}`;
}

/** How much was recorded, or null while the recording runs or its audio is still arriving and the total is unknown. */
export function durationLabel(meeting: Pick<Meeting, "status" | "recording">): string | null {
  if (meeting.recording !== undefined) {
    return clock(meeting.recording.duration_ms);
  }
  return meeting.status === "scheduled" ? text.noDuration : null;
}

export function gapLabel(gap: RecordingGap): string {
  return `${clock(gap.start_ms)} a ${clock(gap.end_ms)}`;
}

export function formatDate(value: string, timeZone: string): string {
  return new Intl.DateTimeFormat("pt-BR", { dateStyle: "long", timeStyle: "short", timeZone }).format(new Date(value));
}

export function whenLabel(meeting: Pick<Meeting, "scheduled_at" | "time_zone">): string {
  return meeting.scheduled_at === null ? text.unscheduled : formatDate(meeting.scheduled_at, meeting.time_zone);
}
