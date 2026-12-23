import { act, renderHook } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { errorReply, FakeNetwork, providersFor } from "../testing/fakeApi.tsx";
import { useLogin } from "./useLogin.ts";

const attempt = { login_attempt_token: "attempt-1", expires_at: "2026-12-21T10:10:00Z", second_factor: "authenticator_app" };

function setUp(network: FakeNetwork) {
  const { Providers, queryClient } = providersFor(network);
  const hook = renderHook(() => useLogin(), { wrapper: Providers });
  return { ...hook, queryClient };
}

describe("useLogin", () => {
  it("asks for the second factor the API chose after the password is accepted", async () => {
    const network = new FakeNetwork().reply("POST /login", { status: 200, body: { ...attempt, second_factor: "email_code" } });
    const { result } = setUp(network);

    await act(() => result.current.submitCredentials("ana@exemplo.example", "a sturdy passphrase 42"));

    expect(result.current.step).toEqual({ name: "second-factor", factor: "email_code" });
    expect(network.callsTo("POST /login")[0]?.body).toEqual({ email: "ana@exemplo.example", password: "a sturdy passphrase 42" });
    expect(result.current.error).toBeNull();
  });

  it("stays on the credentials step and explains a wrong password", async () => {
    const network = new FakeNetwork().reply("POST /login", errorReply(401, "invalid_credentials"));
    const { result } = setUp(network);

    await act(() => result.current.submitCredentials("ana@exemplo.example", "wrong"));

    expect(result.current.step).toEqual({ name: "credentials" });
    expect(result.current.error).toBe("E-mail ou senha incorretos. Confira os dados e tente de novo.");
  });

  it("confirms the code with the attempt token and reloads the session", async () => {
    const network = new FakeNetwork()
      .reply("POST /login", { status: 200, body: attempt })
      .reply("POST /login/second-factor", { status: 201, body: { session_token: "never-read", expires_at: "2026-12-21T10:10:00Z" } });
    const { result, queryClient } = setUp(network);
    queryClient.setQueryData(["session"], null);

    await act(() => result.current.submitCredentials("ana@exemplo.example", "pw"));
    await act(() => result.current.submitCode("123456"));

    const call = network.callsTo("POST /login/second-factor")[0];
    expect(call?.authorization).toBe("Bearer attempt-1");
    expect(call?.body).toEqual({ code: "123456" });
    expect(queryClient.getQueryState(["session"])?.isInvalidated).toBe(true);
  });

  it("keeps the second-factor step after a wrong code", async () => {
    const network = new FakeNetwork()
      .reply("POST /login", { status: 200, body: attempt })
      .reply("POST /login/second-factor", errorReply(401, "invalid_second_factor_code"));
    const { result } = setUp(network);

    await act(() => result.current.submitCredentials("ana@exemplo.example", "pw"));
    await act(() => result.current.submitCode("000000"));

    expect(result.current.step).toEqual({ name: "second-factor", factor: "authenticator_app" });
    expect(result.current.error).toBe("Código incorreto. Confira o código mais recente e tente de novo.");
  });

  it("returns to the credentials step when the attempt ended", async () => {
    const network = new FakeNetwork()
      .reply("POST /login", { status: 200, body: attempt })
      .reply("POST /login/second-factor", errorReply(401, "login_attempt_ended"));
    const { result } = setUp(network);

    await act(() => result.current.submitCredentials("ana@exemplo.example", "pw"));
    await act(() => result.current.submitCode("123456"));

    expect(result.current.step).toEqual({ name: "credentials" });
    expect(result.current.error).toBe("O tempo para confirmar o login acabou. Informe e-mail e senha de novo.");
  });

  it("goes back to the credentials step on request and forgets the attempt", async () => {
    const network = new FakeNetwork().reply("POST /login", { status: 200, body: attempt });
    const { result } = setUp(network);

    await act(() => result.current.submitCredentials("ana@exemplo.example", "pw"));
    act(() => result.current.back());

    expect(result.current.step).toEqual({ name: "credentials" });
  });
});
