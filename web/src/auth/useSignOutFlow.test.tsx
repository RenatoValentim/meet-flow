import { act, renderHook, waitFor } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { errorReply, FakeNetwork, providersFor } from "../testing/fakeApi.tsx";
import { useSignOutFlow } from "./useSignOutFlow.ts";

const chunkRoute = "PUT /organizations/org-1/meetings/m-1/audio/segments/1/chunks/1";
const session = { expires_at: "2026-12-21T10:00:00Z", active_organization_id: "org-1", organizations: [{ id: "org-1", name: "Alfa" }] };

async function setup(network: FakeNetwork, withAudio: boolean) {
  const rendered = providersFor(network);
  const { queryClient, queue } = rendered;
  queryClient.setQueryData(["session"], session);
  if (withAudio) {
    await queue.begin({ meetingId: "m-1", organizationId: "org-1", deviceSecret: "secret-1", startedAt: 0 });
    await queue.accept("m-1", { segment: 1, number: 1, offsetMs: 0, endOffsetMs: 5000, blob: new Blob(["a"]), mediaType: "audio/webm" });
  }
  const flow = renderHook(() => useSignOutFlow(), { wrapper: rendered.Providers });
  return { ...rendered, flow };
}

describe("sign out flow", () => {
  it("asks to confirm when nothing waits on the device, and signs out without sending anything", async () => {
    const network = new FakeNetwork().reply("DELETE /session", { status: 204 });
    const { flow, queryClient } = await setup(network, false);

    act(() => flow.result.current.request());
    expect(flow.result.current.stage).toBe("confirming");

    await act(() => flow.result.current.signOut());

    expect(queryClient.getQueryData(["session"])).toBeNull();
  });

  it("warns first when audio is still waiting, and offers to send it before leaving", async () => {
    const network = new FakeNetwork().reply(chunkRoute, { status: 0 });
    const { flow } = await setup(network, true);

    act(() => flow.result.current.request());

    expect(flow.result.current.stage).toBe("warning");
    expect(network.callsTo("DELETE /session")).toHaveLength(0);
  });

  it("signs out by itself once the waiting audio has been confirmed", async () => {
    const network = new FakeNetwork().reply(chunkRoute, { status: 0 }, { status: 201, body: { duplicate: false } }).reply("DELETE /session", { status: 204 });
    const { flow, queryClient } = await setup(network, true);
    act(() => flow.result.current.request());

    act(() => flow.result.current.sendFirst());

    expect(flow.result.current.stage).toBe("sending");
    await waitFor(() => expect(queryClient.getQueryData(["session"])).toBeNull());
    expect(network.callsTo(chunkRoute).length).toBeGreaterThan(1);
  });

  it("keeps the User signed in while sending, and lets them cancel", async () => {
    const network = new FakeNetwork().reply(chunkRoute, { status: 0 });
    const { flow, queryClient } = await setup(network, true);
    act(() => flow.result.current.request());
    act(() => flow.result.current.sendFirst());

    act(() => flow.result.current.cancel());

    expect(flow.result.current.stage).toBe("closed");
    expect(queryClient.getQueryData(["session"])).toEqual(session);
  });

  it("keeps sending when the warning is dismissed after the User chose to send, and closes it when dismissed unanswered", async () => {
    const network = new FakeNetwork().reply(chunkRoute, { status: 0 });
    const { flow } = await setup(network, true);
    act(() => flow.result.current.request());
    act(() => flow.result.current.dismissed());
    expect(flow.result.current.stage).toBe("closed");

    act(() => flow.result.current.request());
    act(() => flow.result.current.sendFirst());
    act(() => flow.result.current.dismissed());

    expect(flow.result.current.stage).toBe("sending");
  });

  it("deletes the waiting audio and the device secret when the User leaves without sending it", async () => {
    const network = new FakeNetwork().reply(chunkRoute, { status: 0 }).reply("DELETE /session", { status: 204 });
    const { flow, store, queryClient } = await setup(network, true);
    act(() => flow.result.current.request());

    await act(() => flow.result.current.signOut());

    expect(queryClient.getQueryData(["session"])).toBeNull();
    expect(await store.recordings()).toEqual([]);
    expect(await store.waiting("m-1")).toBe(0);
  });

  it("keeps the audio when the sign out itself fails", async () => {
    const network = new FakeNetwork().reply(chunkRoute, { status: 0 }).reply("DELETE /session", errorReply(503, "unavailable"));
    const { flow, store } = await setup(network, true);
    act(() => flow.result.current.request());

    await act(() => flow.result.current.signOut());

    expect(await store.waiting("m-1")).toBe(1);
    expect(flow.result.current.error).not.toBeNull();
  });
});
