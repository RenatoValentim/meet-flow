import { describe, expect, it } from "vitest";
import { audioLabel, clock, durationLabel, gapLabel, statusLabel, whenLabel } from "./meetingText.ts";

describe("meetingText", () => {
  it("names every state in Portuguese", () => {
    expect(statusLabel("paused")).toBe("Em pausa");
    expect(statusLabel("uploading")).toBe("Enviando áudio");
    expect(audioLabel(null)).toBe("Ainda sem áudio");
    expect(audioLabel("discarded")).toBe("Descartado por quem organizou a reunião");
  });

  it("writes recording time as a clock", () => {
    expect(clock(0)).toBe("0:00");
    expect(clock(65_000)).toBe("1:05");
    expect(clock(3_725_000)).toBe("1:02:05");
  });

  it("describes a gap by where it starts and ends", () => {
    expect(gapLabel({ start_ms: 600_000, end_ms: 645_000 })).toBe("10:00 a 10:45");
  });

  it("shows the date in the meeting's time zone, or says none was set", () => {
    expect(whenLabel({ scheduled_at: null, time_zone: "America/Sao_Paulo" })).toBe("Sem data marcada");
    expect(whenLabel({ scheduled_at: "2026-12-21T15:00:00Z", time_zone: "America/Sao_Paulo" })).toContain("12:00");
  });

  it("tells the recorded duration only when it is known, or that nothing was recorded yet", () => {
    expect(durationLabel({ status: "recorded", recording: { duration_ms: 65_000, gaps: [], complete: true } })).toBe("1:05");
    expect(durationLabel({ status: "scheduled" })).toBe("Sem gravação");
    expect(durationLabel({ status: "recording" })).toBeNull();
    expect(durationLabel({ status: "paused" })).toBeNull();
    expect(durationLabel({ status: "uploading" })).toBeNull();
  });
});
