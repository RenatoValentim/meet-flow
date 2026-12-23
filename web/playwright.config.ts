import { defineConfig, devices } from "@playwright/test";

const webOrigin = process.env["WEB_ORIGIN"] ?? "https://localhost:5173";
const apiUrl = process.env["MEET_FLOW_API_URL"] ?? "http://127.0.0.1:8090";

const browser = process.env["E2E_BROWSER"];

interface Shard {
  current: number;
  total: number;
}

/** `E2E_SHARD=2/4` runs the second of four slices of the suite, so CI can run the slices in parallel jobs. */
function shardOf(raw: string | undefined): Shard | undefined {
  const match = /^(\d+)\/(\d+)$/.exec(raw ?? "");
  return match?.[1] === undefined || match[2] === undefined ? undefined : { current: Number(match[1]), total: Number(match[2]) };
}

const shard = shardOf(process.env["E2E_SHARD"]);

const projects = [
  { name: "webkit", use: { ...devices["iPhone 15"] } },
  {
    name: "chromium",
    use: { ...devices["Pixel 7"], launchOptions: { args: ["--ignore-certificate-errors"] } },
  },
];

export default defineConfig({
  testDir: "e2e",
  globalSetup: "./e2e/globalSetup.ts",
  fullyParallel: false,
  workers: 1,
  retries: process.env["CI"] ? 1 : 0,
  ...(shard === undefined ? {} : { shard }),
  timeout: 60_000,
  reporter: process.env["CI"] ? [["list"], ["html", { open: "never" }]] : [["list"]],
  use: {
    baseURL: webOrigin,
    ignoreHTTPSErrors: true,
    trace: "retain-on-failure",
    locale: "pt-BR",
  },
  projects: projects.filter((project) => browser === undefined || project.name === browser),
  webServer: [
    {
      command: "bash scripts/api.sh",
      url: `${apiUrl}/session`,
      reuseExistingServer: !process.env["CI"],
      timeout: 180_000,
      stdout: "pipe",
      stderr: "pipe",
    },
    {
      command: "pnpm exec vite build && pnpm exec vite preview",
      url: webOrigin,
      ignoreHTTPSErrors: true,
      reuseExistingServer: !process.env["CI"],
      timeout: 180_000,
    },
  ],
});
