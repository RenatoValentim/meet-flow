import { render, waitFor } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { FakeNetwork, errorReply, providersFor } from "../testing/fakeApi.tsx";
import { ResumeUploads } from "./ResumeUploads.tsx";

const chunkRoute = "PUT /organizations/org-1/meetings/m-1/audio/segments/1/chunks/1";
const session = { expires_at: "2026-12-21T10:00:00Z", active_organization_id: "org-1", organizations: [{ id: "org-1", name: "Alfa" }] };

async function leftOnDevice(network: FakeNetwork) {
  const rendered = providersFor(network);
  await rendered.store.begin({
    meetingId: "m-1",
    organizationId: "org-1",
    deviceSecret: "secret-1",
    startedAt: 0,
    segments: [],
    ended: true,
    finishSent: true,
  });
  await rendered.store.saveChunk({ meetingId: "m-1", segment: 1, number: 1, offsetMs: 0, endOffsetMs: 5000, mediaType: "audio/webm", checksum: "x", bytes: new TextEncoder().encode("a").buffer });
  return rendered;
}

describe("resume uploads", () => {
  it("sends what a previous run left on the device once the User is signed in", async () => {
    const network = new FakeNetwork().reply("GET /session", { status: 200, body: session }).reply(chunkRoute, { status: 201, body: {} });
    const { Providers, store } = await leftOnDevice(network);

    render(<ResumeUploads />, { wrapper: Providers });

    await waitFor(async () => expect(await store.recordings()).toEqual([]));
    expect(network.callsTo(chunkRoute)).toHaveLength(1);
  });

  it("sends nothing while nobody is signed in", async () => {
    const network = new FakeNetwork().reply("GET /session", errorReply(401, "authentication_required")).reply(chunkRoute, { status: 201, body: {} });
    const { Providers, store } = await leftOnDevice(network);

    render(<ResumeUploads />, { wrapper: Providers });

    await waitFor(() => expect(network.callsTo("GET /session")).toHaveLength(1));
    await new Promise((resolve) => setTimeout(resolve, 30));
    expect(network.callsTo(chunkRoute)).toHaveLength(0);
    expect(await store.waiting("m-1")).toBe(1);
  });
});
