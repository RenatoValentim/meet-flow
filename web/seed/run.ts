import { spawn } from "node:child_process";
import { existsSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { SeedApi } from "./apiClient.ts";
import { FreshCodes } from "./freshCodes.ts";
import { MailpitMailbox } from "./mailbox.ts";
import { seedDatabase } from "./seed.ts";
import { seedDirectory, statePath, usedStepsPath, type SeedState } from "./state.ts";
import { secretFromAuthenticatorUri } from "./totp.ts";
import { fileUsedSteps } from "./usedSteps.ts";

const apiUrl = process.env["MEET_FLOW_API_URL"] ?? "http://127.0.0.1:8090";
const mailApiUrl = process.env["MEET_FLOW_MAIL_API_URL"] ?? "http://127.0.0.1:58025";
const webRoot = join(dirname(fileURLToPath(import.meta.url)), "..");
const apiScript = join(webRoot, "scripts", "api.sh");
const platformAdminPath = join(seedDirectory, "platform-admin.json");
const platformAdminEmail = "platform@seed.example";
const platformAdminPassword = "a sturdy passphrase 42";

function createPlatformAdmin(): Promise<string> {
  return new Promise((resolve, reject) => {
    const child = spawn("bash", [apiScript, "create-first-platform-admin", platformAdminEmail], {
      cwd: webRoot,
      stdio: ["pipe", "pipe", "pipe"],
    });
    let output = "";
    let errors = "";
    child.stdout.on("data", (chunk: Buffer) => (output += chunk.toString()));
    child.stderr.on("data", (chunk: Buffer) => (errors += chunk.toString()));
    child.on("close", (code) => {
      const line = output.split("\n").find((candidate) => candidate.startsWith("otpauth://"));
      if (code === 0 && line !== undefined) {
        resolve(line.trim());
      } else {
        reject(new Error(errors.trim() || `create-first-platform-admin exited with ${code}`));
      }
    });
    child.stdin.end(`${platformAdminPassword}\n`);
  });
}

async function platformAdminSecret(): Promise<string> {
  if (existsSync(platformAdminPath)) {
    return (JSON.parse(readFileSync(platformAdminPath, "utf8")) as { totpSecret: string }).totpSecret;
  }
  const secret = secretFromAuthenticatorUri(await createPlatformAdmin());
  mkdirSync(seedDirectory, { recursive: true });
  writeFileSync(platformAdminPath, JSON.stringify({ totpSecret: secret }));
  return secret;
}

async function main(): Promise<void> {
  if (existsSync(statePath)) {
    console.log(`already seeded (${statePath}); delete .seed/ and reset the database to seed again`);
    return;
  }
  const secret = await platformAdminSecret();
  const state: SeedState = await seedDatabase({
    api: new SeedApi(apiUrl),
    apiUrl,
    mailbox: new MailpitMailbox(mailApiUrl),
    codes: new FreshCodes({
      now: () => Date.now(),
      sleep: (ms) => new Promise((resolve) => setTimeout(resolve, ms)),
      used: fileUsedSteps(usedStepsPath),
    }),
    platformAdmin: { email: platformAdminEmail, password: platformAdminPassword, totpSecret: secret },
    log: (line) => console.log(line),
  });
  writeFileSync(statePath, JSON.stringify(state, null, 2));
  console.log(`seeded ${state.accounts.length} accounts in ${Object.keys(state.organizations).length} Organizations`);
}

main().catch((error: unknown) => {
  console.error(error instanceof Error ? error.message : error);
  process.exitCode = 1;
});
