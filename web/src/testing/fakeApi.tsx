import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import type { ReactNode } from "react";
import { ApiProvider } from "../api/ApiProvider.tsx";
import { IDBFactory } from "fake-indexeddb";
import { createApiClient } from "../api/client.ts";
import { deferredLocalStore, openLocalStore, type LocalStore } from "../recording/localStore.ts";
import { RecordingQueue } from "../recording/recordingQueue.ts";
import { RecordingQueueProvider } from "../recording/RecordingQueueProvider.tsx";
import { guardExchange } from "./contractGuard.ts";

export interface RecordedCall {
  method: string;
  path: string;
  body: unknown;
  authorization: string | null;
  headers: Headers;
  bytes: Blob | undefined;
}

/** A reply of status 0 is a network failure: the request never reached the server. */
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
      headers,
      bytes: init.body instanceof Blob ? init.body : undefined,
    });
    const queue = this.replies.get(`${method} ${path}`);
    const reply = queue && queue.length > 1 ? queue.shift() : queue?.[0];
    if (reply === undefined) {
      return Promise.reject(new TypeError(`no reply for ${method} ${path}`));
    }
    if (reply.status === 0) {
      return Promise.reject(new TypeError("network down"));
    }
    guardExchange({ method, path, requestBody: this.calls[this.calls.length - 1]?.body, requestHeaders: headers, status: reply.status, responseBody: reply.body });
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

/** What the API answers for a chunk it kept now, and for one it already had. */
export const chunkStored: Reply = {
  status: 201,
  body: { segment: 1, number: 1, offset_ms: 0, media_type: "audio/webm", size_bytes: 5, checksum: "a".repeat(64), duplicate: false },
};
export const chunkAlreadyStored: Reply = { status: 200, body: { ...(chunkStored.body as object), duplicate: true } };

/** What the API answers to finish a recording whose audio has not all arrived. */
export const finished: Reply = {
  status: 200,
  body: {
    id: "m-1",
    department_id: "d-1",
    title: "Planejamento",
    agenda: "",
    scheduled_at: null,
    time_zone: "America/Sao_Paulo",
    status: "uploading",
    confidential: false,
    audio_state: null,
    audio_expires_at: null,
  },
};

export function errorReply(status: number, code: string, headers: Record<string, string> = {}): Reply {
  return { status, body: { error: { code, message: "English text" } }, headers };
}

/** The providers a screen needs, over a fake network and a fake IndexedDB. Waits between upload retries last one tick. */
export function providersFor(network: FakeNetwork, store?: LocalStore) {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  const client = createApiClient(network.fetcher);
  const localStore = store ?? deferredLocalStore(openLocalStore(new IDBFactory()));
  const queue = new RecordingQueue({
    api: client,
    store: localStore,
    wait: () => new Promise((resolve) => setTimeout(resolve, 0)),
  });
  function Providers({ children }: { children: ReactNode }) {
    return (
      <QueryClientProvider client={queryClient}>
        <ApiProvider client={client}>
          <RecordingQueueProvider queue={queue}>{children}</RecordingQueueProvider>
        </ApiProvider>
      </QueryClientProvider>
    );
  }
  return { Providers, queryClient, queue, store: localStore };
}
