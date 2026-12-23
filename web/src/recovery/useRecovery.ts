import { useQuery } from "@tanstack/react-query";
import { useCallback, useState } from "react";
import { useApi } from "../api/ApiProvider.tsx";
import { ApiError } from "../api/client.ts";
import { describeError } from "../messages.ts";
import type { SecondFactor } from "../auth/sessionApi.ts";

const unavailableCode = "recovery_unavailable";

interface RecoveryView {
  expires_at: string;
  second_factor: SecondFactor;
}

interface NewFactor {
  second_factor: SecondFactor;
  authenticator_uri?: string;
}

export type RecoveryStep =
  | { name: "loading" }
  | { name: "unavailable" }
  | { name: "failed"; message: string }
  | { name: "form"; factor: SecondFactor }
  | { name: "lost-factor" }
  | { name: "enrol"; uri: string; key: string }
  | { name: "done"; replacedFactor: boolean };

type Progress = { name: "lost-factor" } | { name: "enrol"; uri: string; key: string } | { name: "done"; replacedFactor: boolean } | { name: "unavailable" };

function setupKey(uri: string): string {
  try {
    return new URL(uri).searchParams.get("secret") ?? "";
  } catch {
    return "";
  }
}

/**
 * A password recovery through its emailed link: view the link, then either set the new password with
 * the current second-factor code, or, when that factor is lost, replace it. The link's token is never
 * stored; it only travels in the request paths.
 */
export function useRecovery(token: string) {
  const api = useApi();
  const path = `/password-recovery/${encodeURIComponent(token)}`;
  const view = useQuery({
    queryKey: ["password-recovery", token],
    queryFn: () => api.get<RecoveryView>(path),
    retry: false,
    staleTime: Infinity,
    gcTime: 0,
  });
  const [progress, setProgress] = useState<Progress | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [pending, setPending] = useState(false);

  const attempt = useCallback(async (action: () => Promise<Progress | null>) => {
    setPending(true);
    setError(null);
    try {
      setProgress(await action());
    } catch (failure) {
      if (failure instanceof ApiError && failure.code === unavailableCode) {
        setProgress({ name: "unavailable" });
      } else {
        setError(describeError(failure));
      }
    } finally {
      setPending(false);
    }
  }, []);

  const complete = useCallback(
    (password: string, code: string) =>
      attempt(async () => {
        await api.post(path, { password, code });
        return { name: "done", replacedFactor: false };
      }),
    [api, attempt, path],
  );

  const replaceFactor = useCallback(
    (password: string, secondFactor: SecondFactor) =>
      attempt(async () => {
        const created = await api.post<NewFactor | undefined>(`${path}/new-second-factor`, { password, second_factor: secondFactor });
        if (created?.authenticator_uri === undefined) {
          return { name: "done", replacedFactor: true };
        }
        return { name: "enrol", uri: created.authenticator_uri, key: setupKey(created.authenticator_uri) };
      }),
    [api, attempt, path],
  );

  const confirmFactor = useCallback(
    (code: string) =>
      attempt(async () => {
        await api.post(`${path}/new-second-factor/confirmation`, { code });
        return { name: "done", replacedFactor: true };
      }),
    [api, attempt, path],
  );

  const chooseLostFactor = useCallback(() => {
    setError(null);
    setProgress({ name: "lost-factor" });
  }, []);

  const backToForm = useCallback(() => {
    setError(null);
    setProgress(null);
  }, []);

  return { step: stepOf(view, progress), error, pending, complete, replaceFactor, confirmFactor, chooseLostFactor, backToForm, retry: view.refetch };
}

function stepOf(view: { data: RecoveryView | undefined; error: Error | null }, progress: Progress | null): RecoveryStep {
  if (progress !== null) {
    return progress;
  }
  if (view.error instanceof ApiError && view.error.code === unavailableCode) {
    return { name: "unavailable" };
  }
  if (view.error !== null) {
    return { name: "failed", message: describeError(view.error) };
  }
  if (view.data === undefined) {
    return { name: "loading" };
  }
  return { name: "form", factor: view.data.second_factor };
}
