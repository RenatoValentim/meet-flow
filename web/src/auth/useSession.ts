import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useCallback, useState } from "react";
import { useApi } from "../api/ApiProvider.tsx";
import { ApiError } from "../api/client.ts";
import { describeError } from "../messages.ts";
import { useRecordingQueue } from "../recording/RecordingQueueProvider.tsx";
import { sessionQueryKey, type Session } from "./sessionApi.ts";
import { unauthorized } from "../api/httpStatus.ts";

/** The current session, or null when nobody is signed in. Other failures stay errors. */
export function useSession() {
  const api = useApi();
  return useQuery({
    queryKey: sessionQueryKey,
    queryFn: async (): Promise<Session | null> => {
      try {
        return await api.get<Session>("/session");
      } catch (failure) {
        if (failure instanceof ApiError && failure.status === unauthorized) {
          return null;
        }
        throw failure;
      }
    },
    staleTime: Infinity,
    refetchOnWindowFocus: false,
  });
}

/** Makes an Organization the active one. Resolves to whether the API accepted the choice. */
export function useChooseOrganization() {
  const api = useApi();
  const queryClient = useQueryClient();
  const [error, setError] = useState<string | null>(null);
  const [pending, setPending] = useState(false);

  const choose = useCallback(
    async (organizationId: string): Promise<boolean> => {
      setPending(true);
      setError(null);
      try {
        const session = await api.put<Session>("/session/active-organization", { organization_id: organizationId });
        queryClient.setQueryData(sessionQueryKey, session);
        return true;
      } catch (failure) {
        setError(describeError(failure));
        return false;
      } finally {
        setPending(false);
      }
    },
    [api, queryClient],
  );

  return { choose, error, pending };
}

/** Ends the session, then deletes every audio chunk and device secret left on this device (LOC-2). A sign out that fails keeps them. */
export function useSignOut() {
  const api = useApi();
  const queryClient = useQueryClient();
  const queue = useRecordingQueue();
  const [error, setError] = useState<string | null>(null);
  const [pending, setPending] = useState(false);

  const signOut = useCallback(async () => {
    setPending(true);
    setError(null);
    try {
      await api.delete("/session");
    } catch (failure) {
      if (!(failure instanceof ApiError && failure.status === unauthorized)) {
        setError(describeError(failure));
        setPending(false);
        return;
      }
    }
    await queue.clear().catch(() => undefined);
    queryClient.removeQueries({ predicate: (query) => query.queryKey[0] !== sessionQueryKey[0] });
    queryClient.setQueryData(sessionQueryKey, null);
    setPending(false);
  }, [api, queryClient, queue]);

  return { signOut, error, pending };
}
