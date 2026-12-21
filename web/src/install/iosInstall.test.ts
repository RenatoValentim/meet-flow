import { describe, expect, it } from "vitest";
import { needsIosInstall, type DeviceFacts } from "./iosInstall.ts";

const iphoneSafari: DeviceFacts = {
  userAgent: "Mozilla/5.0 (iPhone; CPU iPhone OS 18_4 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.4 Mobile/15E148 Safari/604.1",
  platform: "iPhone",
  maxTouchPoints: 5,
  standalone: false,
  displayModeStandalone: false,
};

describe("needsIosInstall", () => {
  it("is true for an iPhone browser tab", () => {
    expect(needsIosInstall(iphoneSafari)).toBe(true);
  });

  it("is true for an iPad that reports itself as a Mac", () => {
    expect(needsIosInstall({ ...iphoneSafari, userAgent: "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)", platform: "MacIntel" })).toBe(true);
  });

  it("is false once the app runs from the Home Screen", () => {
    expect(needsIosInstall({ ...iphoneSafari, standalone: true })).toBe(false);
    expect(needsIosInstall({ ...iphoneSafari, displayModeStandalone: true })).toBe(false);
  });

  it("is false on a desktop Mac and on Android", () => {
    expect(needsIosInstall({ ...iphoneSafari, userAgent: "Mozilla/5.0 (Macintosh)", platform: "MacIntel", maxTouchPoints: 0 })).toBe(false);
    expect(needsIosInstall({ ...iphoneSafari, userAgent: "Mozilla/5.0 (Linux; Android 14; Pixel 7)", platform: "Linux armv81" })).toBe(false);
  });
});
