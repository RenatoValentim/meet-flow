import { act, renderHook } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { errorReply, FakeNetwork, providersFor } from "../testing/fakeApi.tsx";
import { useRequestRecovery } from "./useRequestRecovery.ts";

function setUp(network: FakeNetwork) {
  const { Providers } = providersFor(network);
  return renderHook(() => useRequestRecovery(), { wrapper: Providers });
}

describe("useRequestRecovery", () => {
  it("marks the request as sent without saying whether the email has an account", async () => {
    const network = new FakeNetwork().reply("POST /password-recovery", { status: 202, body: { message: "If this email can log in" } });
    const { result } = setUp(network);

    await act(() => result.current.request("ana@exemplo.example"));

    expect(network.callsTo("POST /password-recovery")[0]?.body).toEqual({ email: "ana@exemplo.example" });
    expect(result.current.sentTo).toBe("ana@exemplo.example");
    expect(result.current.error).toBeNull();
  });

  it("explains a failure and stays unsent", async () => {
    const { result } = setUp(new FakeNetwork().reply("POST /password-recovery", errorReply(429, "too_many_attempts", { "Retry-After": "600" })));

    await act(() => result.current.request("ana@exemplo.example"));

    expect(result.current.sentTo).toBeNull();
    expect(result.current.error).toBe("Muitas tentativas. Aguarde 10 minutos e tente de novo.");
  });

  it("lets the person ask again for another email", async () => {
    const network = new FakeNetwork().reply("POST /password-recovery", { status: 202, body: { message: "" } });
    const { result } = setUp(network);

    await act(() => result.current.request("ana@exemplo.example"));
    act(() => result.current.reset());

    expect(result.current.sentTo).toBeNull();
  });
});
