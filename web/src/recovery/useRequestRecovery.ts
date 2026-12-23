import { useCallback, useState } from "react";
import { useApi } from "../api/ApiProvider.tsx";
import { describeError } from "../messages.ts";

/** Asks the API to mail a recovery link. The answer never says whether the email has an account. */
export function useRequestRecovery() {
  const api = useApi();
  const [sentTo, setSentTo] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [pending, setPending] = useState(false);

  const request = useCallback(
    async (email: string) => {
      setPending(true);
      setError(null);
      try {
        await api.post("/password-recovery", { email });
        setSentTo(email);
      } catch (failure) {
        setError(describeError(failure));
      } finally {
        setPending(false);
      }
    },
    [api],
  );

  const reset = useCallback(() => {
    setSentTo(null);
    setError(null);
  }, []);

  return { sentTo, error, pending, request, reset };
}
