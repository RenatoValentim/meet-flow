import { describe, expect, it } from "vitest";
import { secretFromAuthenticatorUri, totpCode } from "./totp.ts";

const rfc6238Secret = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ";

describe("totpCode", () => {
  it.each([
    [59, "287082"],
    [1111111109, "081804"],
    [1111111111, "050471"],
    [1234567890, "005924"],
    [2000000000, "279037"],
  ])("matches the RFC 6238 SHA-1 vector at %d seconds", (seconds, expected) => {
    expect(totpCode(rfc6238Secret, seconds * 1000)).toBe(expected);
  });

  it("accepts lowercase secrets and padding", () => {
    expect(totpCode("gezdgnbvgy3tqojqgezdgnbvgy3tqojq====", 59_000)).toBe("287082");
  });
});

describe("secretFromAuthenticatorUri", () => {
  it("reads the secret parameter", () => {
    expect(
      secretFromAuthenticatorUri("otpauth://totp/meet-flow:ana%40exemplo.example?secret=ABCDEF234567&issuer=meet-flow"),
    ).toBe("ABCDEF234567");
  });

  it("rejects text that is not an authenticator URI", () => {
    expect(() => secretFromAuthenticatorUri("hello")).toThrow("authenticator");
  });
});
