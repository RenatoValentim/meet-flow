import { defineConfig } from "@playwright/test";

const apiUrl = process.env["MEET_FLOW_API_URL"] ?? "http://127.0.0.1:8090";

export default defineConfig({
  testDir: "contract",
  globalSetup: "./e2e/globalSetup.ts",
  fullyParallel: false,
  workers: 1,
  retries: 0,
  timeout: 180_000,
  reporter: process.env["CI"] ? [["list"], ["html", { open: "never", outputFolder: "playwright-report-contract" }]] : [["list"]],
  webServer: {
    command: "bash scripts/api.sh",
    url: `${apiUrl}/session`,
    reuseExistingServer: !process.env["CI"],
    timeout: 180_000,
    stdout: "pipe",
    stderr: "pipe",
  },
});
