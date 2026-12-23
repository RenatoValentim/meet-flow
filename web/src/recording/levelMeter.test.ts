import { describe, expect, it } from "vitest";
import { rmsLevel } from "./levelMeter.ts";

describe("level meter", () => {
  it("reads silence as zero", () => {
    expect(rmsLevel(new Uint8Array(64).fill(128))).toBe(0);
  });

  it("reads a full-scale wave as one", () => {
    const wave = Uint8Array.from({ length: 64 }, (_, index) => (index % 2 === 0 ? 0 : 255));
    expect(rmsLevel(wave)).toBeCloseTo(1, 1);
  });

  it("reads a quieter wave as a lower level", () => {
    const quiet = Uint8Array.from({ length: 64 }, (_, index) => (index % 2 === 0 ? 108 : 148));
    expect(rmsLevel(quiet)).toBeGreaterThan(0);
    expect(rmsLevel(quiet)).toBeLessThan(0.3);
  });

  it("reads no samples as zero", () => {
    expect(rmsLevel(new Uint8Array(0))).toBe(0);
  });
});
