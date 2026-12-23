export class SeedApiError extends Error {
  readonly status: number;
  readonly code: string;

  constructor(method: string, path: string, status: number, code: string) {
    super(`${method} ${path} -> ${status} ${code}`);
    this.name = "SeedApiError";
    this.status = status;
    this.code = code;
  }
}

/** The seed talks to the API directly with Bearer tokens, the way a native client would. */
export class SeedApi {
  private readonly baseUrl: string;
  private readonly clientAddress: string | undefined;

  /** `clientAddress` is sent as X-Forwarded-For, which the API honors only when started with a trusted proxy. */
  constructor(baseUrl: string, clientAddress?: string) {
    this.baseUrl = baseUrl;
    this.clientAddress = clientAddress;
  }

  async call<T>(method: string, path: string, options: { bearer?: string; body?: unknown } = {}): Promise<T> {
    const headers: Record<string, string> = {};
    if (this.clientAddress !== undefined) {
      headers["X-Forwarded-For"] = this.clientAddress;
    }
    if (options.bearer !== undefined) {
      headers["Authorization"] = `Bearer ${options.bearer}`;
    }
    const init: RequestInit = { method, headers };
    if (options.body !== undefined) {
      headers["Content-Type"] = "application/json";
      init.body = JSON.stringify(options.body);
    }
    const response = await fetch(this.baseUrl + path, init);
    const text = await response.text();
    if (!response.ok) {
      const code = (JSON.parse(text || "{}") as { error?: { code?: string } }).error?.code ?? "unknown";
      throw new SeedApiError(method, path, response.status, code);
    }
    return (text === "" ? undefined : JSON.parse(text)) as T;
  }
}
