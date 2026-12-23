import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useCallback, useState } from "react";
import { useApi } from "../api/ApiProvider.tsx";
import type { SecondFactor } from "../auth/sessionApi.ts";
import { sessionQueryKey } from "../auth/sessionApi.ts";
import { describeError } from "../messages.ts";
import {
  invitationPath,
  invitationQueryKey,
  manualKeyOf,
  type AccountCreated,
  type EmailProof,
  type InvitationView,
  type Profile,
} from "./invitationApi.ts";

export type AcceptanceStep =
  | { name: "welcome" }
  | { name: "email-code" }
  | { name: "profile"; hasLogin: boolean }
  | { name: "authenticator"; uri: string; manualKey: string }
  | { name: "signed-in" }
  | { name: "done" };

/**
 * The invitation journey: confirm the email code, create the account (or join with the existing
 * login), register the authenticator. The proof token and the password stay in memory only. Accepting
 * as a new User starts the session (the API sets the HttpOnly cookie), so that journey ends signed in;
 * joining with an existing login ends at "done".
 */
export function useInvitationAcceptance(token: string) {
  const api = useApi();
  const queryClient = useQueryClient();
  const path = invitationPath(token);
  const invitation = useQuery({
    queryKey: invitationQueryKey(token),
    queryFn: () => api.get<InvitationView>(path),
    retry: false,
    staleTime: Infinity,
  });
  const [step, setStep] = useState<AcceptanceStep>({ name: "welcome" });
  const [proof, setProof] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [pending, setPending] = useState(false);

  const run = useCallback(async (action: () => Promise<void>) => {
    setPending(true);
    setError(null);
    try {
      await action();
    } catch (failure) {
      setError(describeError(failure));
    } finally {
      setPending(false);
    }
  }, []);

  const accept = useCallback(
    async (code: string) => {
      await api.post(`${path}/acceptance`, { code }, { bearer: proof });
      await queryClient.invalidateQueries({ queryKey: sessionQueryKey });
      setStep({ name: "signed-in" });
    },
    [api, path, proof, queryClient],
  );

  const sendEmailCode = useCallback(
    () =>
      run(async () => {
        await api.post(`${path}/email-code`);
        setStep({ name: "email-code" });
      }),
    [api, path, run],
  );

  const confirmEmailCode = useCallback(
    (code: string) =>
      run(async () => {
        const confirmed = await api.post<EmailProof>(`${path}/email-code/confirmation`, { code });
        setProof(confirmed.proof_token);
        setStep({ name: "profile", hasLogin: confirmed.has_login });
      }),
    [api, path, run],
  );

  const createAccount = useCallback(
    (profile: Profile, factor: SecondFactor) =>
      run(async () => {
        const created = await api.post<AccountCreated>(
          `${path}/account`,
          { name: profile.name, job_title: profile.jobTitle, password: profile.password, second_factor: factor },
          { bearer: proof },
        );
        if (created.authenticator_uri === undefined) {
          await accept("");
        } else {
          setStep({ name: "authenticator", uri: created.authenticator_uri, manualKey: manualKeyOf(created.authenticator_uri) });
        }
      }),
    [accept, api, path, proof, run],
  );

  const registerAuthenticator = useCallback((code: string) => run(() => accept(code)), [accept, run]);

  const joinWithLogin = useCallback(
    (profile: Profile, code: string) =>
      run(async () => {
        await api.post(
          `${path}/membership`,
          { name: profile.name, job_title: profile.jobTitle, password: profile.password, code },
          { bearer: proof },
        );
        setStep({ name: "done" });
      }),
    [api, path, proof, run],
  );

  const restart = useCallback(() => {
    setError(null);
    setProof("");
    setStep({ name: "welcome" });
  }, []);

  return { invitation, step, error, pending, sendEmailCode, confirmEmailCode, createAccount, registerAuthenticator, joinWithLogin, restart };
}
