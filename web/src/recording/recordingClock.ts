const msPerMinute = 60_000;

/** The longest a recording can run: the API closes it this long after it started, pauses included. */
export const recordingLimitMs = 90 * msPerMinute;

const warningLeadMs = 10 * msPerMinute;

/** Time left before the API's deadline, never negative. */
export function remainingMs(deadline: string, now: number): number {
  return Math.max(0, Date.parse(deadline) - now);
}

/** Time since the recording started, derived from the API's deadline, between zero and the limit. */
export function elapsedMs(deadline: string, now: number): number {
  return Math.min(recordingLimitMs, Math.max(0, recordingLimitMs - (Date.parse(deadline) - now)));
}

/** Whether the recording has run 1 hour 20 minutes, which is when the User is warned the limit is near. */
export function isNearDeadline(deadline: string, now: number): boolean {
  return remainingMs(deadline, now) <= warningLeadMs;
}

const firstTakeoverSegment = 100;

/**
 * The first segment number a device that takes a recording over uses. It does not know the segments the
 * previous device sent, so it starts above any a phone could have reached, and by the minute so that a
 * later takeover starts above this one.
 */
export function takeoverSegment(startedAt: number, now: number): number {
  return firstTakeoverSegment + Math.floor(Math.min(recordingLimitMs, Math.max(0, now - startedAt)) / msPerMinute);
}
