import { defineConfig, devices } from "@playwright/test";

const webOrigin = process.env["WEB_ORIGIN"] ?? "https://localhost:5173";
const apiUrl = process.env["MEET_FLOW_API_URL"] ?? "http://127.0.0.1:8090";

export default defineConfig({
  testDir: "e2e",
  globalSetup: "./e2e/globalSetup.ts",
  fullyParallel: false,
  workers: 1,
  retries: process.env["CI"] ? 1 : 0,
  timeout: 60_000,
  reporter: process.env["CI"] ? [["list"], ["html", { open: "never" }]] : [["list"]],
  use: {
    baseURL: webOrigin,
    ignoreHTTPSErrors: true,
    trace: "retain-on-failure",
    locale: "pt-BR",
  },
  projects: [
    { name: "webkit", use: { ...devices["iPhone 15"] } },
    {
      name: "chromium",
      use: { ...devices["Pixel 7"], launchOptions: { args: ["--ignore-certificate-errors"] } },
    },
  ],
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
