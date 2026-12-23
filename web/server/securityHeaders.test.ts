import { describe, expect, it } from "vitest";
import { securityHeaders } from "./securityHeaders.ts";

function directives(policy: string): Map<string, string[]> {
  return new Map(
    policy
      .split(";")
      .map((part) => part.trim().split(/\s+/))
      .filter((parts) => parts[0] !== "")
      .map(([name, ...sources]) => [name ?? "", sources]),
  );
}

describe("securityHeaders", () => {
  const production = securityHeaders({ development: false });
  const policy = directives(production["Content-Security-Policy"] ?? "");

  it("allows only the app's own scripts and connections", () => {
    expect(policy.get("default-src")).toEqual(["'self'"]);
    expect(policy.get("script-src")).toEqual(["'self'"]);
    expect(policy.get("connect-src")).toEqual(["'self'"]);
    expect(policy.get("media-src")).toEqual(["'self'", "blob:"]);
  });

  it("refuses framing, other bases, and other form targets", () => {
    expect(policy.get("frame-ancestors")).toEqual(["'none'"]);
    expect(policy.get("base-uri")).toEqual(["'self'"]);
    expect(policy.get("form-action")).toEqual(["'self'"]);
    expect(policy.get("object-src")).toEqual(["'none'"]);
  });

  it("lets the component library style itself and loads images only from the app", () => {
    expect(policy.get("style-src")).toEqual(["'self'", "'unsafe-inline'"]);
    expect(policy.get("img-src")).toEqual(["'self'"]);
  });

  it("never allows inline or eval scripts", () => {
    expect(production["Content-Security-Policy"]).not.toMatch(/unsafe-eval|script-src[^;]*unsafe-inline/);
  });

  it("sends the other D14 headers", () => {
    expect(production["Referrer-Policy"]).toBe("no-referrer");
    expect(production["Permissions-Policy"]).toBe("microphone=(self)");
    expect(production["X-Content-Type-Options"]).toBe("nosniff");
  });

  it("lets the development server reach its hot reload socket and nothing more in scripts", () => {
    const development = directives(securityHeaders({ development: true })["Content-Security-Policy"] ?? "");
    expect(development.get("connect-src")).toEqual(["'self'", "wss://localhost:*"]);
    expect(development.get("script-src")).toEqual(["'self'", "'unsafe-inline'"]);
    expect(development.get("frame-ancestors")).toEqual(["'none'"]);
  });
});
