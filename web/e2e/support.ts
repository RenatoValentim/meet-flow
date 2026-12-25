import { expect, test as base, type Locator, type Page } from "@playwright/test";
import { randomInt, randomUUID } from "node:crypto";
import { mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { FreshCodes } from "../seed/freshCodes.ts";
import { codeIn, MailpitMailbox } from "../seed/mailbox.ts";
import { SeedApi } from "../seed/apiClient.ts";
import { password as seededPassword, provisionMember } from "../seed/seed.ts";
import { loadState, seedDirectory, usedStepsPath, type AccountKind, type SeedAccount, type SeedState } from "../seed/state.ts";
import { fileUsedSteps } from "../seed/usedSteps.ts";

const apiUrl = process.env["MEET_FLOW_API_URL"] ?? "http://127.0.0.1:8090";
const mailApiUrl = process.env["MEET_FLOW_MAIL_API_URL"] ?? "http://127.0.0.1:58025";
const allocationPath = join(seedDirectory, "allocation.json");

export const state: SeedState = loadState();
export const mailbox = new MailpitMailbox(mailApiUrl);
const freshCodes = new FreshCodes({
  now: () => Date.now(),
  sleep: (ms) => new Promise((resolve) => setTimeout(resolve, ms)),
  used: fileUsedSteps(usedStepsPath),
});

function readCounters(): Record<string, number> {
  try {
    return JSON.parse(readFileSync(allocationPath, "utf8")) as Record<string, number>;
  } catch {
    return {};
  }
}

/** The next unused account of a kind, cycling through the seeded pool so two tests never share a TOTP step. */
export function allocate(kind: Exclude<AccountKind, "admin">): SeedAccount {
  const pool = state.accounts.filter((account) => account.kind === kind);
  const counters = readCounters();
  const index = counters[kind] ?? 0;
  mkdirSync(seedDirectory, { recursive: true });
  writeFileSync(allocationPath, JSON.stringify({ ...counters, [kind]: index + 1 }));
  const account = pool[index % pool.length];
  if (account === undefined) {
    throw new Error(`no seeded ${kind} accounts`);
  }
  return account;
}

const forwardedFor = "X-Forwarded-For";

function randomClientAddress(): string {
  return `10.${randomInt(256)}.${randomInt(256)}.${randomInt(1, 255)}`;
}

const adminSessions = new Map<string, Promise<string>>();

/**
 * The session token of the admin of an Organization, signed in once per worker. Signing in again needs a new
 * authenticator step, which can mean waiting up to 30 seconds, so tests that only need an admin share one session.
 */
export function adminSession(organizationKey: string): Promise<string> {
  const known = adminSessions.get(organizationKey);
  if (known !== undefined) {
    return known;
  }
  const signedIn = signInAdmin(organizationKey);
  adminSessions.set(organizationKey, signedIn);
  return signedIn;
}

async function signInAdmin(organizationKey: string): Promise<string> {
  const admin = state.accounts.find((account) => account.email === `admin-${organizationKey}@seed.example`);
  if (admin?.totpSecret == null) {
    throw new Error(`no seeded admin for ${organizationKey}`);
  }
  const api = new SeedApi(apiUrl);
  const attempt = await api.call<{ login_attempt_token: string }>("POST", "/login", { body: { email: admin.email, password: admin.password } });
  const session = await api.call<{ session_token: string }>("POST", "/login/second-factor", {
    bearer: attempt.login_attempt_token,
    body: { code: await authenticatorCodeFor(admin.totpSecret) },
  });
  return session.session_token;
}

/**
 * A new account of the kind in Beta, with an email nobody else used, so the per-email limits of the API
 * (password recovery, login codes) never carry over between tests or runs. Beta, because Alfa's admin already
 * invites the whole seeded pool and the API limits how many invitations one inviter sends an hour. It takes a
 * few seconds: use it only where a test spends the email's limits.
 */
export async function freshAccount(kind: "member" | "emailcode"): Promise<SeedAccount> {
  const beta = state.organizations["beta"];
  if (beta === undefined) {
    throw new Error("the seed has no Beta Organization");
  }
  const id = randomUUID().slice(0, 8);
  const account: SeedAccount = {
    kind,
    email: `${kind}-fresh-${id}@seed.example`,
    password: seededPassword,
    name: `${kind} fresh ${id}`,
    totpSecret: null,
    organizations: ["beta"],
  };
  await provisionMember(
    { api: new SeedApi(apiUrl, randomClientAddress()), apiUrl, mailbox, codes: freshCodes, platformAdmin: state.platformAdmin, log: () => undefined },
    { adminToken: await adminSession("beta"), organization: beta, account },
  );
  return account;
}

export function authenticatorCode(account: SeedAccount): Promise<string> {
  if (account.totpSecret === null) {
    throw new Error(`${account.email} uses email codes`);
  }
  return freshCodes.next(account.totpSecret);
}

export async function emailedCode(account: SeedAccount, before: number): Promise<string> {
  return codeIn(await mailbox.newest(account.email, before));
}

export const organizationName = (key: string): string => state.organizations[key]?.name ?? key;

export function textField(page: Page, name: string): Locator {
  return page
    .locator(".ion-page:not(.ion-page-hidden)")
    .getByRole("textbox", { name })
    .and(page.locator("input:not(.cloned-input), textarea"))
    .last();
}

export async function fillCredentials(page: Page, email: string, password: string): Promise<void> {
  await textField(page, "E-mail").fill(email);
  await page.getByLabel("Senha").fill(password);
  await page.getByRole("button", { name: "Continuar" }).click();
}

export async function fillCode(page: Page, code: string): Promise<void> {
  await textField(page, "Código de 6 dígitos").fill(code);
  await page.getByRole("button", { name: "Entrar", exact: true }).click();
}

export async function signIn(page: Page, account: SeedAccount): Promise<void> {
  await page.goto("/login");
  await fillCredentials(page, account.email, account.password);
  await fillCode(page, await authenticatorCode(account));
}

const screens = ".ion-page:not(:has(.ion-page))";

function someScreenIsSeen(page: Page): Promise<boolean> {
  return page.evaluate((selector) => {
    const found = [...document.querySelectorAll(selector)];
    return found.length === 0 || found.some((screen) => screen.checkVisibility({ opacityProperty: true, visibilityProperty: true }));
  }, screens);
}

export const test = base.extend<{ policyViolations: string[]; clientAddress: string; screenIsSeen: undefined }>({
  screenIsSeen: [
    async ({ page }, use) => {
      await use(undefined);
      if (!page.isClosed()) {
        await expect.poll(() => someScreenIsSeen(page), "the test ended on a page nobody can see").toBe(true);
      }
    },
    { auto: true },
  ],
  clientAddress: [
    async ({ context }, use) => {
      const address = randomClientAddress();
      await context.setExtraHTTPHeaders({ [forwardedFor]: address });
      await use(address);
    },
    { auto: true },
  ],
  policyViolations: [
    async ({ page }, use) => {
      const violations: string[] = [];
      page.on("console", (message) => {
        if (/content security policy|refused to/i.test(message.text())) {
          violations.push(message.text());
        }
      });
      await page.addInitScript(() => {
        document.addEventListener("securitypolicyviolation", (event) => {
          console.error(`Content Security Policy violation: ${event.violatedDirective} ${event.blockedURI}`);
        });
      });
      await use(violations);
      expect(violations, "the page broke its own Content Security Policy").toEqual([]);
    },
    { auto: true },
  ],
});

export { expect };

export function authenticatorCodeFor(secret: string): Promise<string> {
  return freshCodes.next(secret);
}

/** Expects an element to be seen, also when what surrounds it could be transparent, which `toBeVisible` accepts. */
export async function expectSeen(element: Locator): Promise<void> {
  await expect.poll(() => element.evaluate((found) => found.checkVisibility({ opacityProperty: true, visibilityProperty: true }))).toBe(true);
}
