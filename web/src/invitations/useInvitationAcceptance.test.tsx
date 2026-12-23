import type { ApiError } from "../api/client.ts";
import { act, renderHook, waitFor } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { errorReply, FakeNetwork, providersFor } from "../testing/fakeApi.tsx";
import { manualKeyOf } from "./invitationApi.ts";
import { useInvitationAcceptance } from "./useInvitationAcceptance.ts";

const view = { organization_name: "Alfa", role: "collaborator", invited_by: "Ana", expires_at: "2026-12-27T10:00:00Z" };
const profile = { name: "Bia", jobTitle: "Analista", password: "a sturdy passphrase 42" };
const started = { session_token: "session-1", expires_at: "2026-12-30T10:00:00Z", active_organization_id: "org-1" };
const uri = "otpauth://totp/Meet%20Flow:bia?secret=JBSWY3DPEHPK3PXP&issuer=Meet%20Flow";

async function setUp(network: FakeNetwork) {
  network.reply("GET /invitations/tok", { status: 200, body: view });
  const { Providers } = providersFor(network);
  const hook = renderHook(() => useInvitationAcceptance("tok"), { wrapper: Providers });
  await waitFor(() => expect(hook.result.current.invitation.isSuccess || hook.result.current.invitation.isError).toBe(true));
  return hook;
}

describe("useInvitationAcceptance", () => {
  it("walks a new User through code, account, and authenticator", async () => {
    const network = new FakeNetwork()
      .reply("POST /invitations/tok/email-code", { status: 204 })
      .reply("POST /invitations/tok/email-code/confirmation", { status: 200, body: { proof_token: "proof-1", has_login: false } })
      .reply("POST /invitations/tok/account", { status: 200, body: { second_factor: "authenticator_app", authenticator_uri: uri } })
      .reply("POST /invitations/tok/acceptance", { status: 201, body: started });
    const { result } = await setUp(network);

    await act(() => result.current.sendEmailCode());
    expect(result.current.step).toEqual({ name: "email-code" });
    await act(() => result.current.confirmEmailCode("123456"));
    expect(result.current.step).toEqual({ name: "profile", hasLogin: false });
    await act(() => result.current.createAccount(profile, "authenticator_app"));
    expect(result.current.step).toEqual({ name: "authenticator", uri, manualKey: "JBSWY3DPEHPK3PXP" });
    await act(() => result.current.registerAuthenticator("654321"));

    expect(result.current.step).toEqual({ name: "signed-in" });
    const account = network.callsTo("POST /invitations/tok/account")[0];
    expect(account?.authorization).toBe("Bearer proof-1");
    expect(account?.body).toEqual({ name: "Bia", job_title: "Analista", password: profile.password, second_factor: "authenticator_app" });
    expect(network.callsTo("POST /invitations/tok/acceptance")[0]?.body).toEqual({ code: "654321" });
  });

  it("finishes at once when the second factor is the email code", async () => {
    const network = new FakeNetwork()
      .reply("POST /invitations/tok/email-code/confirmation", { status: 200, body: { proof_token: "p", has_login: false } })
      .reply("POST /invitations/tok/account", { status: 200, body: { second_factor: "email_code" } })
      .reply("POST /invitations/tok/acceptance", { status: 201, body: started });
    const { result } = await setUp(network);

    await act(() => result.current.confirmEmailCode("123456"));
    await act(() => result.current.createAccount(profile, "email_code"));

    expect(result.current.step).toEqual({ name: "signed-in" });
  });

  it("joins a new Organization with the existing login", async () => {
    const network = new FakeNetwork()
      .reply("POST /invitations/tok/email-code/confirmation", { status: 200, body: { proof_token: "p2", has_login: true } })
      .reply("POST /invitations/tok/membership", { status: 201 });
    const { result } = await setUp(network);

    await act(() => result.current.confirmEmailCode("123456"));
    expect(result.current.step).toEqual({ name: "profile", hasLogin: true });
    await act(() => result.current.joinWithLogin(profile, "111222"));

    expect(result.current.step).toEqual({ name: "done" });
    const call = network.callsTo("POST /invitations/tok/membership")[0];
    expect(call?.authorization).toBe("Bearer p2");
    expect(call?.body).toEqual({ name: "Bia", job_title: "Analista", password: profile.password, code: "111222" });
  });

  it("stays on the step and explains a wrong email code", async () => {
    const network = new FakeNetwork().reply("POST /invitations/tok/email-code/confirmation", errorReply(401, "email_code_invalid"));
    const { result } = await setUp(network);

    await act(() => result.current.confirmEmailCode("000000"));

    expect(result.current.step).toEqual({ name: "welcome" });
    expect(result.current.error).toBe("Código incorreto. Confira o código mais recente no seu e-mail ou peça outro.");
  });

  it("explains a weak password and keeps the account step", async () => {
    const network = new FakeNetwork()
      .reply("POST /invitations/tok/email-code/confirmation", { status: 200, body: { proof_token: "p", has_login: false } })
      .reply("POST /invitations/tok/account", errorReply(400, "password_too_short"));
    const { result } = await setUp(network);

    await act(() => result.current.confirmEmailCode("123456"));
    await act(() => result.current.createAccount(profile, "authenticator_app"));

    expect(result.current.step).toEqual({ name: "profile", hasLogin: false });
    expect(result.current.error).toBe("A senha precisa ter pelo menos 8 caracteres.");
  });

  it("reports an expired invitation", async () => {
    const network = new FakeNetwork().reply("GET /invitations/tok", errorReply(410, "invitation_expired"));
    const { Providers } = providersFor(network);
    const { result } = renderHook(() => useInvitationAcceptance("tok"), { wrapper: Providers });

    await waitFor(() => expect(result.current.invitation.isError).toBe(true));
    expect((result.current.invitation.error as ApiError).code).toBe("invitation_expired");
  });
});

describe("manualKeyOf", () => {
  it("returns an empty key for text that is not a URI", () => {
    expect(manualKeyOf("nonsense")).toBe("");
  });
});
