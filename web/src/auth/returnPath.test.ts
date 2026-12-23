import { describe, expect, it } from "vitest";
import { homePath, safeReturnPath } from "./returnPath.ts";

describe("safeReturnPath", () => {
  it("keeps an internal path with its query and fragment", () => {
    expect(safeReturnPath("/meetings/42?tab=audio#top")).toBe("/meetings/42?tab=audio#top");
  });

  it.each([
    ["an absolute URL", "https://evil.example/steal"],
    ["a protocol-relative URL", "//evil.example"],
    ["a backslash host", "/\\evil.example"],
    ["a javascript URL", "javascript:alert(1)"],
    ["a relative path", "meetings/42"],
    ["a tab inside the slashes", "/\t/evil.example"],
    ["a newline", "/meetings\n/evil"],
    ["an empty value", ""],
    ["the login page itself", "/login"],
    ["a login subpath", "/login?next=/x"],
  ])("falls back to home for %s", (_name, candidate) => {
    expect(safeReturnPath(candidate)).toBe(homePath);
  });

  it("falls back to home when nothing was asked", () => {
    expect(safeReturnPath(null)).toBe(homePath);
    expect(safeReturnPath(undefined)).toBe(homePath);
  });
});
