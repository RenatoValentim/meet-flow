import { describe, expect, it } from "vitest";
import { countSegments, loadSegment, type AudioFetcher } from "./audioApi.ts";

const notFound = () =>
  new Response(JSON.stringify({ error: { code: "segment_not_found" } }), { status: 404, headers: { "Content-Type": "application/json" } });
const audio = () => new Response("sound", { status: 200, headers: { "Content-Type": "audio/mp4" } });

describe("audioApi", () => {
  it("counts segments until the first one that does not exist", async () => {
    const asked: string[] = [];
    const fetcher: AudioFetcher = (input) => {
      asked.push(input);
      return Promise.resolve(asked.length <= 2 ? audio() : notFound());
    };
    await expect(countSegments(fetcher, "org-1", "m-1")).resolves.toBe(2);
    expect(asked[0]).toBe("/api/organizations/org-1/meetings/m-1/audio/segments/1");
  });

  it("raises an expired audio instead of counting it as no segments", async () => {
    const fetcher: AudioFetcher = () =>
      Promise.resolve(new Response(JSON.stringify({ error: { code: "audio_expired" } }), { status: 410 }));
    await expect(countSegments(fetcher, "org-1", "m-1")).rejects.toMatchObject({ code: "audio_expired" });
  });

  it("loads one segment as a blob, sending the session cookie", async () => {
    let init: RequestInit = {};
    const fetcher: AudioFetcher = (_input, received) => {
      init = received;
      return Promise.resolve(audio());
    };
    const blob = await loadSegment(fetcher, "org-1", "m-1", 1);
    expect(await blob.text()).toBe("sound");
    expect(init.credentials).toBe("same-origin");
  });

  it("explains a network failure", async () => {
    const fetcher: AudioFetcher = () => Promise.reject(new TypeError("offline"));
    await expect(loadSegment(fetcher, "org-1", "m-1", 1)).rejects.toMatchObject({ code: "network_error" });
  });
});
