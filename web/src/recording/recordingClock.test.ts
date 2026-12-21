import { describe, expect, it } from "vitest";
import { elapsedMs, isNearDeadline, recordingLimitMs, remainingMs, takeoverSegment } from "./recordingClock.ts";

const minute = 60_000;
const deadline = "2026-12-20T12:30:00Z";
const startedAt = Date.parse(deadline) - recordingLimitMs;

describe("recording clock", () => {
  it("counts the time since the recording started from the server's deadline", () => {
    expect(elapsedMs(deadline, startedAt)).toBe(0);
    expect(elapsedMs(deadline, startedAt + 5 * minute + 2000)).toBe(5 * minute + 2000);
  });

  it("counts what is left until the deadline and never goes below zero", () => {
    expect(remainingMs(deadline, startedAt + 85 * minute)).toBe(5 * minute);
    expect(remainingMs(deadline, startedAt + 95 * minute)).toBe(0);
  });

  it("is not elapsed beyond the limit nor before the start", () => {
    expect(elapsedMs(deadline, startedAt + 100 * minute)).toBe(recordingLimitMs);
    expect(elapsedMs(deadline, startedAt - minute)).toBe(0);
  });

  it("warns from one hour and twenty minutes on", () => {
    expect(isNearDeadline(deadline, startedAt + 80 * minute - 1)).toBe(false);
    expect(isNearDeadline(deadline, startedAt + 80 * minute)).toBe(true);
    expect(isNearDeadline(deadline, startedAt + 89 * minute)).toBe(true);
  });

  it("starts a takeover above the segments of a phone, and above an earlier takeover", () => {
    expect(takeoverSegment(startedAt, startedAt)).toBe(100);
    expect(takeoverSegment(startedAt, startedAt + 12 * minute + 5000)).toBe(112);
    expect(takeoverSegment(startedAt, startedAt + 5 * recordingLimitMs)).toBe(190);
  });
});
