import { expect, test as base, type Locator, type Page } from "@playwright/test";
import { mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { FreshCodes } from "../seed/freshCodes.ts";
import { codeIn, MailpitMailbox } from "../seed/mailbox.ts";
import { loadState, seedDirectory, usedStepsPath, type AccountKind, type SeedAccount, type SeedState } from "../seed/state.ts";
import { fileUsedSteps } from "../seed/usedSteps.ts";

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

export const test = base.extend<{ policyViolations: string[] }>({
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
