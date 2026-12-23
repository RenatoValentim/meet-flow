import { act, renderHook, waitFor } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { errorReply, FakeNetwork, providersFor } from "../testing/fakeApi.tsx";
import { useRecovery } from "./useRecovery.ts";

const view = { expires_at: "2026-12-21T10:30:00Z", second_factor: "authenticator_app" };
const uri = "otpauth://totp/Meet%20Flow:ana@exemplo.example?secret=JBSWY3DPEHPK3PXP&issuer=Meet%20Flow";

async function open(network: FakeNetwork) {
  const { Providers } = providersFor(network);
  const hook = renderHook(() => useRecovery("tok-1"), { wrapper: Providers });
  await waitFor(() => expect(hook.result.current.step.name).not.toBe("loading"));
  return hook;
}

describe("useRecovery", () => {
  it("asks for the factor the link's owner has", async () => {
    const { result } = await open(new FakeNetwork().reply("GET /password-recovery/tok-1", { status: 200, body: view }));

    expect(result.current.step).toEqual({ name: "form", factor: "authenticator_app" });
  });

  it("tells that an expired or used link is unavailable", async () => {
    const { result } = await open(new FakeNetwork().reply("GET /password-recovery/tok-1", errorReply(410, "recovery_unavailable")));

    expect(result.current.step).toEqual({ name: "unavailable" });
  });

  it("shows a retry for failures that are not about the link", async () => {
    const { result } = await open(new FakeNetwork().reply("GET /password-recovery/tok-1", errorReply(503, "busy")));

    expect(result.current.step).toEqual({
      name: "failed",
      message: "O servidor está ocupado. Aguarde um instante e tente de novo.",
    });
  });

  it("sets the new password with the current code", async () => {
    const network = new FakeNetwork()
      .reply("GET /password-recovery/tok-1", { status: 200, body: view })
      .reply("POST /password-recovery/tok-1", { status: 204 });
    const { result } = await open(network);

    await act(() => result.current.complete("a sturdy passphrase 42", "123456"));

    expect(network.callsTo("POST /password-recovery/tok-1")[0]?.body).toEqual({ password: "a sturdy passphrase 42", code: "123456" });
    expect(result.current.step).toEqual({ name: "done", replacedFactor: false });
  });

  it("keeps the form and explains a wrong code", async () => {
    const network = new FakeNetwork()
      .reply("GET /password-recovery/tok-1", { status: 200, body: view })
      .reply("POST /password-recovery/tok-1", errorReply(401, "invalid_second_factor_code"));
    const { result } = await open(network);

    await act(() => result.current.complete("a sturdy passphrase 42", "000000"));

    expect(result.current.step).toEqual({ name: "form", factor: "authenticator_app" });
    expect(result.current.error).toBe("Código incorreto. Confira o código mais recente e tente de novo.");
  });

  it("moves to unavailable when the link ends while the form is open", async () => {
    const network = new FakeNetwork()
      .reply("GET /password-recovery/tok-1", { status: 200, body: view })
      .reply("POST /password-recovery/tok-1", errorReply(410, "recovery_unavailable"));
    const { result } = await open(network);

    await act(() => result.current.complete("a sturdy passphrase 42", "123456"));

    expect(result.current.step).toEqual({ name: "unavailable" });
  });

  it("explains a rejected password", async () => {
    const network = new FakeNetwork()
      .reply("GET /password-recovery/tok-1", { status: 200, body: view })
      .reply("POST /password-recovery/tok-1", errorReply(400, "password_too_well_known"));
    const { result } = await open(network);

    await act(() => result.current.complete("password1234", "123456"));

    expect(result.current.error).toBe("Essa senha é muito comum. Escolha outra, mais difícil de adivinhar.");
  });

  it("replaces a lost authenticator: new password, new authenticator, then its first code", async () => {
    const network = new FakeNetwork()
      .reply("GET /password-recovery/tok-1", { status: 200, body: view })
      .reply("POST /password-recovery/tok-1/new-second-factor", { status: 200, body: { second_factor: "authenticator_app", authenticator_uri: uri } })
      .reply("POST /password-recovery/tok-1/new-second-factor/confirmation", { status: 204 });
    const { result } = await open(network);

    act(() => result.current.chooseLostFactor());
    expect(result.current.step).toEqual({ name: "lost-factor" });
    await act(() => result.current.replaceFactor("a sturdy passphrase 42", "authenticator_app"));

    expect(network.callsTo("POST /password-recovery/tok-1/new-second-factor")[0]?.body).toEqual({
      password: "a sturdy passphrase 42",
      second_factor: "authenticator_app",
    });
    expect(result.current.step).toEqual({ name: "enrol", uri, key: "JBSWY3DPEHPK3PXP" });

    await act(() => result.current.confirmFactor("654321"));

    expect(network.callsTo("POST /password-recovery/tok-1/new-second-factor/confirmation")[0]?.body).toEqual({ code: "654321" });
    expect(result.current.step).toEqual({ name: "done", replacedFactor: true });
  });

  it("finishes at once when the new factor is email codes", async () => {
    const network = new FakeNetwork()
      .reply("GET /password-recovery/tok-1", { status: 200, body: view })
      .reply("POST /password-recovery/tok-1/new-second-factor", { status: 204 });
    const { result } = await open(network);

    act(() => result.current.chooseLostFactor());
    await act(() => result.current.replaceFactor("a sturdy passphrase 42", "email_code"));

    expect(result.current.step).toEqual({ name: "done", replacedFactor: true });
  });

  it("keeps the enrolment step after a wrong first code", async () => {
    const network = new FakeNetwork()
      .reply("GET /password-recovery/tok-1", { status: 200, body: view })
      .reply("POST /password-recovery/tok-1/new-second-factor", { status: 200, body: { second_factor: "authenticator_app", authenticator_uri: uri } })
      .reply("POST /password-recovery/tok-1/new-second-factor/confirmation", errorReply(401, "invalid_second_factor_code"));
    const { result } = await open(network);

    act(() => result.current.chooseLostFactor());
    await act(() => result.current.replaceFactor("a sturdy passphrase 42", "authenticator_app"));
    await act(() => result.current.confirmFactor("000000"));

    expect(result.current.step.name).toBe("enrol");
    expect(result.current.error).toBe("Código incorreto. Confira o código mais recente e tente de novo.");
  });

  it("goes back from the lost-factor step to the form", async () => {
    const { result } = await open(new FakeNetwork().reply("GET /password-recovery/tok-1", { status: 200, body: view }));

    act(() => result.current.chooseLostFactor());
    act(() => result.current.backToForm());

    expect(result.current.step).toEqual({ name: "form", factor: "authenticator_app" });
  });
});
