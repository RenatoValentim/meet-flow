import { useQueryClient } from "@tanstack/react-query";
import { useCallback, useState } from "react";
import { useApi } from "../api/ApiProvider.tsx";
import { ApiError } from "../api/client.ts";
import { describeError } from "../messages.ts";
import { sessionQueryKey, type LoginAttempt, type SecondFactor } from "./sessionApi.ts";

export type LoginStep = { name: "credentials" } | { name: "second-factor"; factor: SecondFactor };

const attemptEndedCodes: readonly string[] = ["login_attempt_ended", "authentication_required"];

/**
 * The two-step sign in: email and password, then the second factor. The login attempt token stays in
 * memory only; the session itself is the HttpOnly cookie the API sets once the second factor is confirmed.
 */
export function useLogin() {
  const api = useApi();
  const queryClient = useQueryClient();
  const [step, setStep] = useState<LoginStep>({ name: "credentials" });
  const [attemptToken, setAttemptToken] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [pending, setPending] = useState(false);

  const returnToCredentials = useCallback(() => {
    setAttemptToken(null);
    setStep({ name: "credentials" });
  }, []);

  const submitCredentials = useCallback(
    async (email: string, password: string) => {
      setPending(true);
      setError(null);
      try {
        const attempt = await api.post<LoginAttempt>("/login", { email, password });
        setAttemptToken(attempt.login_attempt_token);
        setStep({ name: "second-factor", factor: attempt.second_factor });
      } catch (failure) {
        setError(describeError(failure));
      } finally {
        setPending(false);
      }
    },
    [api],
  );

  const submitCode = useCallback(
    async (code: string) => {
      if (attemptToken === null) {
        return;
      }
      setPending(true);
      setError(null);
      try {
        await api.post("/login/second-factor", { code }, { bearer: attemptToken });
        setAttemptToken(null);
        await queryClient.invalidateQueries({ queryKey: sessionQueryKey });
      } catch (failure) {
        if (failure instanceof ApiError && attemptEndedCodes.includes(failure.code)) {
          returnToCredentials();
          setError(describeError(new ApiError(failure.status, "login_attempt_ended")));
        } else {
          setError(describeError(failure));
        }
      } finally {
        setPending(false);
      }
    },
    [api, attemptToken, queryClient, returnToCredentials],
  );

  const back = useCallback(() => {
    setError(null);
    returnToCredentials();
  }, [returnToCredentials]);

  return { step, error, pending, submitCredentials, submitCode, back };
}
