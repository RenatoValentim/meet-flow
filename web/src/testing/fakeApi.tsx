import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import type { ReactNode } from "react";
import { ApiProvider } from "../api/ApiProvider.tsx";
import { createApiClient } from "../api/client.ts";
import { guardExchange } from "./contractGuard.ts";

export interface RecordedCall {
  method: string;
  path: string;
  body: unknown;
  authorization: string | null;
}

export type Reply = { status: number; body?: unknown; headers?: Record<string, string> };

/** A fake network: answers each `METHOD /path` with the next queued reply and records the calls. */
export class FakeNetwork {
  readonly calls: RecordedCall[] = [];
  private readonly replies = new Map<string, Reply[]>();

  reply(route: string, ...replies: Reply[]): this {
    this.replies.set(route, [...(this.replies.get(route) ?? []), ...replies]);
    return this;
  }

  readonly fetcher = (input: string, init: RequestInit): Promise<Response> => {
    const method = init.method ?? "GET";
    const path = input.replace(/^\/api/, "");
    const headers = new Headers(init.headers);
    this.calls.push({
      method,
      path,
      body: typeof init.body === "string" ? (JSON.parse(init.body) as unknown) : undefined,
      authorization: headers.get("Authorization"),
    });
    const queue = this.replies.get(`${method} ${path}`);
    const reply = queue && queue.length > 1 ? queue.shift() : queue?.[0];
    if (reply === undefined) {
      return Promise.reject(new TypeError(`no reply for ${method} ${path}`));
    }
    guardExchange({ method, path, requestBody: this.calls[this.calls.length - 1]?.body, status: reply.status, responseBody: reply.body });
    const body = reply.body === undefined ? null : JSON.stringify(reply.body);
    return Promise.resolve(
      new Response(body, {
        status: reply.status,
        headers: { "Content-Type": "application/json", ...reply.headers },
      }),
    );
  };

  callsTo(route: string): RecordedCall[] {
    return this.calls.filter((call) => `${call.method} ${call.path}` === route);
  }
}

export function errorReply(status: number, code: string, headers: Record<string, string> = {}): Reply {
  return { status, body: { error: { code, message: "English text" } }, headers };
}

export function providersFor(network: FakeNetwork) {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  const client = createApiClient(network.fetcher);
  function Providers({ children }: { children: ReactNode }) {
    return (
      <QueryClientProvider client={queryClient}>
        <ApiProvider client={client}>{children}</ApiProvider>
      </QueryClientProvider>
    );
  }
  return { Providers, queryClient };
}
