import { createContext, useContext, type ReactNode } from "react";
import { createApiClient, type ApiClient } from "./client.ts";

const ApiContext = createContext<ApiClient | null>(null);
const defaultClient = createApiClient();

/** Supplies the API client to the components below it. Tests pass a client over a fake fetch. */
export function ApiProvider({ client = defaultClient, children }: { client?: ApiClient; children: ReactNode }) {
  return <ApiContext.Provider value={client}>{children}</ApiContext.Provider>;
}

export function useApi(): ApiClient {
  const client = useContext(ApiContext);
  if (client === null) {
    throw new Error("useApi needs an ApiProvider");
  }
  return client;
}
