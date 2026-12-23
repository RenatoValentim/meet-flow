import { describe, expect, it } from "vitest";
import { endpointFor, endpoints, exchangeViolations, pathOf } from "./contract.ts";

const session = { expires_at: "2026-12-21T10:00:00Z", organizations: [{ id: "o1", name: "Alfa" }] };

describe("contract", () => {
  it("has one endpoint per method and path", () => {
    const keys = endpoints.map((endpoint) => `${endpoint.method} ${endpoint.path}`);
    expect(new Set(keys).size).toBe(keys.length);
  });

  it("finds the endpoint a concrete path reaches, ignoring a query", () => {
    expect(endpointFor("GET", "/organizations/o1/meetings/m1")?.name).toBe("meeting");
    expect(endpointFor("GET", "/organizations/o1/meetings?department=d1")?.name).toBe("meetings");
    expect(endpointFor("POST", "/password-recovery/abc/new-second-factor/confirmation")?.name).toBe(
      "recovery new second factor confirmation",
    );
    expect(endpointFor("DELETE", "/organizations/o1/meetings/m1")).toBeUndefined();
  });

  it("knows the call that moves a recording to this device, and what it answers", () => {
    expect(endpointFor("POST", "/organizations/o1/meetings/m1/recording-device")?.name).toBe("take over recording");
    const exchange = { method: "POST", path: "/organizations/o1/meetings/m1/recording-device", requestBody: undefined, status: 200 };
    expect(exchangeViolations({ ...exchange, responseBody: { meeting_id: "m1", recording_device_secret: "s", next_segment: 3 } })).toEqual([]);
    expect(exchangeViolations({ ...exchange, responseBody: { meeting_id: "m1" } })).toEqual([
      "POST /organizations/o1/meetings/m1/recording-device response 200: $.recording_device_secret: missing",
      "POST /organizations/o1/meetings/m1/recording-device response 200: $.next_segment: missing",
    ]);
  });

  it("fills a path from its parameters", () => {
    expect(pathOf("meeting", { organization: "o1", meeting: "a b" })).toBe("/organizations/o1/meetings/a%20b");
  });

  it("accepts a conforming exchange", () => {
    expect(exchangeViolations({ method: "GET", path: "/session", requestBody: undefined, status: 200, responseBody: session })).toEqual([]);
  });

  it("flags an endpoint the contract does not know", () => {
    expect(exchangeViolations({ method: "GET", path: "/sessions", requestBody: undefined, status: 200, responseBody: {} })).toEqual([
      "GET /sessions: not an endpoint of the contract",
    ]);
  });

  it("flags a renamed or removed response field", () => {
    const renamed = { expires_at: session.expires_at, orgs: session.organizations };
    expect(exchangeViolations({ method: "GET", path: "/session", requestBody: undefined, status: 200, responseBody: renamed })).toEqual([
      "GET /session response 200: $.organizations: missing",
    ]);
  });

  it("flags a changed success status", () => {
    expect(exchangeViolations({ method: "POST", path: "/login/second-factor", requestBody: { code: "1" }, status: 200, responseBody: {} })).toEqual([
      "POST /login/second-factor: answered 200, the contract accepts 201",
    ]);
  });

  it("flags a request body with a renamed, missing, or extra field", () => {
    const send = (requestBody: unknown) =>
      exchangeViolations({ method: "POST", path: "/login", requestBody, status: 401, responseBody: { error: { code: "invalid_credentials", message: "x" } } });
    expect(send({ email: "a", password: "b" })).toEqual([]);
    expect(send({ mail: "a", password: "b" })).toEqual([
      "POST /login request: $.email: missing",
      "POST /login request: $.mail: unexpected field",
    ]);
    expect(send(undefined)).toEqual(["POST /login request: $: expected an object, got nothing"]);
  });

  it("flags a body sent where the contract sends none", () => {
    expect(exchangeViolations({ method: "DELETE", path: "/session", requestBody: {}, status: 204, responseBody: undefined })).toEqual([
      "DELETE /session: the contract sends no body",
    ]);
  });

  it("lets a server error carry any body, since a proxy may have answered", () => {
    expect(exchangeViolations({ method: "GET", path: "/session", requestBody: undefined, status: 502, responseBody: undefined })).toEqual([]);
  });

  it("requires the error envelope on a client error", () => {
    expect(exchangeViolations({ method: "GET", path: "/session", requestBody: undefined, status: 401, responseBody: { message: "no" } })).toEqual([
      "GET /session error 401: $.error: missing",
    ]);
  });
});
