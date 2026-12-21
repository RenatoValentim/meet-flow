import { apiPrefix, createApiClient, type ApiClient, type Fetcher } from "../src/api/client.ts";
import { endpointFor, exchangeViolations, sessionCookieName } from "../src/api/contract.ts";

const apiUrl = process.env["MEET_FLOW_API_URL"] ?? "http://127.0.0.1:8090";
const webOrigin = process.env["WEB_ORIGIN"] ?? "https://localhost:5173";

export const exercisedEndpoints = new Set<string>();

/**
 * The web client's own API client, pointed at the real API the way a browser would use it: the session
 * travels in the cookie the API sets, every change of data carries the web app's Origin, and every exchange is
 * checked against the contract.
 */
export class ContractClient {
  readonly violations: string[] = [];
  readonly api: ApiClient;
  sessionCookie: string | null = null;
  lastSetCookie: string | null = null;

  constructor() {
    this.api = createApiClient(this.fetcher);
  }

  /** A request that the contract does not describe, such as the seed data the client never creates. */
  async send(path: string, init: RequestInit): Promise<Response> {
    const headers = new Headers(init.headers);
    const hasBearer = headers.has("Authorization");
    if (this.sessionCookie !== null && !hasBearer) {
      headers.set("Cookie", `${sessionCookieName}=${this.sessionCookie}`);
    }
    if ((init.method ?? "GET") !== "GET") {
      headers.set("Origin", webOrigin);
    }
    return fetch(apiUrl + path, { ...init, headers });
  }

  private rememberCookie(response: Response): void {
    const cookie = response.headers.getSetCookie().find((line) => line.startsWith(`${sessionCookieName}=`));
    if (cookie === undefined) {
      return;
    }
    this.lastSetCookie = cookie;
    const value = (cookie.split(";")[0] ?? "").slice(sessionCookieName.length + 1);
    this.sessionCookie = value === "" ? null : value;
  }

  readonly fetcher: Fetcher = async (input, init) => {
    const path = input.slice(apiPrefix.length);
    const method = init.method ?? "GET";
    const response = await this.send(path, init);
    this.rememberCookie(response);
    const type = response.headers.get("Content-Type") ?? "";
    const text = type.includes("json") ? await response.clone().text() : "";
    const problems = exchangeViolations({
      method,
      path,
      requestBody: typeof init.body === "string" ? (JSON.parse(init.body) as unknown) : undefined,
      requestHeaders: new Headers(init.headers),
      status: response.status,
      responseBody: text === "" ? undefined : (JSON.parse(text) as unknown),
    });
    this.violations.push(...problems);
    const endpoint = endpointFor(method, path);
    if (endpoint !== undefined && problems.length === 0 && response.ok) {
      exercisedEndpoints.add(endpoint.name);
    }
    return response;
  };
}
