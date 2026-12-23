import { act, renderHook, waitFor } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { errorReply, FakeNetwork, providersFor } from "../testing/fakeApi.tsx";
import { useChooseOrganization, useSession, useSignOut } from "./useSession.ts";

const session = {
  expires_at: "2026-12-21T10:00:00Z",
  active_organization_id: "org-1",
  organizations: [
    { id: "org-1", name: "Alfa" },
    { id: "org-2", name: "Beta" },
  ],
};

describe("useSession", () => {
  it("returns the session the cookie belongs to", async () => {
    const network = new FakeNetwork().reply("GET /session", { status: 200, body: session });
    const { Providers } = providersFor(network);

    const { result } = renderHook(() => useSession(), { wrapper: Providers });

    await waitFor(() => expect(result.current.data).toEqual(session));
  });

  it("treats a missing session as signed out, not as a failure", async () => {
    const network = new FakeNetwork().reply("GET /session", errorReply(401, "authentication_required"));
    const { Providers } = providersFor(network);

    const { result } = renderHook(() => useSession(), { wrapper: Providers });

    await waitFor(() => expect(result.current.data).toBeNull());
    expect(result.current.isError).toBe(false);
  });

  it("keeps reporting an unreachable server as a failure", async () => {
    const network = new FakeNetwork().reply("GET /session", { status: 502 });
    const { Providers } = providersFor(network);

    const { result } = renderHook(() => useSession(), { wrapper: Providers });

    await waitFor(() => expect(result.current.isError).toBe(true));
  });
});

describe("useChooseOrganization", () => {
  it("activates the Organization and shows the returned session", async () => {
    const chosen = { ...session, active_organization_id: "org-2" };
    const network = new FakeNetwork().reply("PUT /session/active-organization", { status: 200, body: chosen });
    const { Providers, queryClient } = providersFor(network);
    const { result } = renderHook(() => useChooseOrganization(), { wrapper: Providers });

    await act(() => result.current.choose("org-2"));

    expect(network.callsTo("PUT /session/active-organization")[0]?.body).toEqual({ organization_id: "org-2" });
    expect(queryClient.getQueryData(["session"])).toEqual(chosen);
  });

  it("explains a refusal and keeps the session as it was", async () => {
    const network = new FakeNetwork().reply("PUT /session/active-organization", errorReply(404, "organization_not_found"));
    const { Providers, queryClient } = providersFor(network);
    queryClient.setQueryData(["session"], session);
    const { result } = renderHook(() => useChooseOrganization(), { wrapper: Providers });

    await act(() => result.current.choose("org-9"));

    expect(result.current.error).toBe("Não foi possível abrir essa organização. Escolha outra da lista ou entre de novo.");
    expect(queryClient.getQueryData(["session"])).toEqual(session);
  });
});

describe("useSignOut", () => {
  it("revokes the session and forgets everything cached for the User", async () => {
    const network = new FakeNetwork().reply("DELETE /session", { status: 204 });
    const { Providers, queryClient } = providersFor(network);
    queryClient.setQueryData(["session"], session);
    queryClient.setQueryData(["meetings"], ["private"]);
    const { result } = renderHook(() => useSignOut(), { wrapper: Providers });

    await act(() => result.current.signOut());

    expect(network.callsTo("DELETE /session")).toHaveLength(1);
    expect(queryClient.getQueryData(["session"])).toBeNull();
    expect(queryClient.getQueryData(["meetings"])).toBeUndefined();
  });

  it("shows another mounted screen the signed-out state at once", async () => {
    const network = new FakeNetwork()
      .reply("GET /session", { status: 200, body: session })
      .reply("DELETE /session", { status: 204 });
    const { Providers } = providersFor(network);
    const screen = renderHook(() => useSession(), { wrapper: Providers });
    const button = renderHook(() => useSignOut(), { wrapper: Providers });
    await waitFor(() => expect(screen.result.current.data).toEqual(session));

    await act(() => button.result.current.signOut());

    await waitFor(() => expect(screen.result.current.data).toBeNull());
  });

  it("counts an already ended session as signed out", async () => {
    const network = new FakeNetwork().reply("DELETE /session", errorReply(401, "authentication_required"));
    const { Providers, queryClient } = providersFor(network);
    queryClient.setQueryData(["session"], session);
    const { result } = renderHook(() => useSignOut(), { wrapper: Providers });

    await act(() => result.current.signOut());

    expect(queryClient.getQueryData(["session"])).toBeNull();
    expect(result.current.error).toBeNull();
  });

  it("stays signed in and says so when the server cannot be reached", async () => {
    const network = new FakeNetwork().reply("DELETE /session", { status: 503, body: "down" });
    const { Providers, queryClient } = providersFor(network);
    queryClient.setQueryData(["session"], session);
    const { result } = renderHook(() => useSignOut(), { wrapper: Providers });

    await act(() => result.current.signOut());

    expect(queryClient.getQueryData(["session"])).toEqual(session);
    expect(result.current.error).toBe("O servidor não respondeu. Aguarde um instante e tente de novo.");
  });
});
