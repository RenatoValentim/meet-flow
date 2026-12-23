export const apiPrefix = "/api";

export const networkErrorCode = "network_error";
export const unavailableCode = "unavailable";

/** A failed API call: the HTTP status (0 when the network failed), the API's error code, and any retry delay. */
export class ApiError extends Error {
  readonly status: number;
  readonly code: string;
  readonly retryAfterSeconds: number | null;

  constructor(status: number, code: string, retryAfterSeconds: number | null = null) {
    super(code);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
    this.retryAfterSeconds = retryAfterSeconds;
  }
}

export type Fetcher = (input: string, init: RequestInit) => Promise<Response>;

export interface RequestOptions {
  bearer?: string;
  headers?: Record<string, string>;
}

/** JSON access to the Go API through the `/api` prefix; a `Blob` body is sent as it is, with the headers the caller names. The session itself travels in an HttpOnly cookie. */
export interface ApiClient {
  get<T>(path: string, options?: RequestOptions): Promise<T>;
  post<T>(path: string, body?: unknown, options?: RequestOptions): Promise<T>;
  put<T>(path: string, body?: unknown, options?: RequestOptions): Promise<T>;
  delete<T>(path: string, options?: RequestOptions): Promise<T>;
}

function retryAfter(response: Response): number | null {
  const seconds = Number.parseInt(response.headers.get("Retry-After") ?? "", 10);
  return Number.isFinite(seconds) ? seconds : null;
}

async function failure(response: Response): Promise<ApiError> {
  try {
    const body = (await response.json()) as { error?: { code?: unknown } };
    if (typeof body.error?.code === "string") {
      return new ApiError(response.status, body.error.code, retryAfter(response));
    }
  } catch {
    return new ApiError(response.status, unavailableCode);
  }
  return new ApiError(response.status, unavailableCode);
}

export function createApiClient(fetcher: Fetcher = (input, init) => fetch(input, init)): ApiClient {
  async function send<T>(method: string, path: string, body: unknown, options: RequestOptions): Promise<T> {
    const headers = new Headers();
    const raw = body instanceof Blob;
    if (body !== undefined && !raw) {
      headers.set("Content-Type", "application/json");
    }
    for (const [name, value] of Object.entries(options.headers ?? {})) {
      headers.set(name, value);
    }
    if (options.bearer !== undefined) {
      headers.set("Authorization", `Bearer ${options.bearer}`);
    }
    const init: RequestInit = { method, headers, credentials: "same-origin" };
    if (body !== undefined) {
      init.body = raw ? body : JSON.stringify(body);
    }
    let response: Response;
    try {
      response = await fetcher(apiPrefix + path, init);
    } catch {
      throw new ApiError(0, networkErrorCode);
    }
    if (!response.ok) {
      throw await failure(response);
    }
    const text = await response.text();
    return (text === "" ? undefined : JSON.parse(text)) as T;
  }

  return {
    get: (path, options = {}) => send("GET", path, undefined, options),
    post: (path, body, options = {}) => send("POST", path, body, options),
    put: (path, body, options = {}) => send("PUT", path, body, options),
    delete: (path, options = {}) => send("DELETE", path, undefined, options),
  };
}
