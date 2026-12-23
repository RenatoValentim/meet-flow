import { describe, expect, it, vi } from "vitest";
import { ApiError, createApiClient } from "./client.ts";

function jsonResponse(status: number, body: unknown, headers: Record<string, string> = {}): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json", ...headers },
  });
}

describe("api client", () => {
  it("sends JSON under /api and returns the parsed body", async () => {
    const fetcher = vi.fn().mockResolvedValue(jsonResponse(200, { expires_at: "2026-12-21T10:00:00Z" }));
    const api = createApiClient(fetcher);

    const body = await api.post<{ expires_at: string }>("/login", { email: "ana@exemplo.example" });

    expect(body.expires_at).toBe("2026-12-21T10:00:00Z");
    const [url, init] = fetcher.mock.calls[0] as [string, RequestInit];
    expect(url).toBe("/api/login");
    expect(init.method).toBe("POST");
    expect(init.credentials).toBe("same-origin");
    expect(new Headers(init.headers).get("Content-Type")).toBe("application/json");
    expect(init.body).toBe('{"email":"ana@exemplo.example"}');
  });

  it("sends a bearer token only when the caller passes one", async () => {
    const fetcher = vi.fn().mockImplementation(() => Promise.resolve(jsonResponse(201, {})));
    const api = createApiClient(fetcher);

    await api.post("/login/second-factor", { code: "123456" }, { bearer: "attempt-token" });
    await api.get("/session");

    const first = new Headers((fetcher.mock.calls[0] as [string, RequestInit])[1].headers);
    const second = new Headers((fetcher.mock.calls[1] as [string, RequestInit])[1].headers);
    expect(first.get("Authorization")).toBe("Bearer attempt-token");
    expect(second.has("Authorization")).toBe(false);
  });

  it("returns undefined for an empty success", async () => {
    const api = createApiClient(vi.fn().mockResolvedValue(new Response(null, { status: 204 })));
    await expect(api.delete("/session")).resolves.toBeUndefined();
  });

  it("raises the error code and retry delay the API reports", async () => {
    const api = createApiClient(
      vi.fn().mockResolvedValue(
        jsonResponse(429, { error: { code: "too_many_attempts", message: "Too many" } }, { "Retry-After": "90" }),
      ),
    );

    const failure = await api.post("/login", {}).catch((error: unknown) => error);

    expect(failure).toBeInstanceOf(ApiError);
    expect(failure).toMatchObject({ status: 429, code: "too_many_attempts", retryAfterSeconds: 90 });
  });

  it("reports an unreachable API when the response is not the API's JSON", async () => {
    const api = createApiClient(vi.fn().mockResolvedValue(new Response("Bad gateway", { status: 502 })));
    await expect(api.get("/session")).rejects.toMatchObject({ status: 502, code: "unavailable" });
  });

  it("reports a network failure as its own code", async () => {
    const api = createApiClient(vi.fn().mockRejectedValue(new TypeError("Failed to fetch")));
    await expect(api.get("/session")).rejects.toMatchObject({ status: 0, code: "network_error" });
  });

  it("sends a Blob as it is, with the headers the caller names and no JSON content type of its own", async () => {
    const fetcher = vi.fn().mockResolvedValue(jsonResponse(201, {}));
    const api = createApiClient(fetcher);
    const audio = new Blob(["abc"]);

    await api.put("/chunk", audio, { headers: { "Content-Type": "audio/webm", "X-Chunk-SHA256": "abc" } });

    const [, init] = fetcher.mock.calls[0] as [string, RequestInit];
    expect(init.body).toBe(audio);
    expect(new Headers(init.headers).get("Content-Type")).toBe("audio/webm");
    expect(new Headers(init.headers).get("X-Chunk-SHA256")).toBe("abc");
  });
});
