import type { Page } from "@playwright/test";
import { SeedApi } from "../seed/apiClient.ts";
import { invitationTokenIn, codeIn } from "../seed/mailbox.ts";
import { authenticatorCodeFor, expect, mailbox, state, test } from "./support.ts";

const api = new SeedApi(state.apiUrl);
const password = "a sturdy passphrase 42";

async function invite(organizationKey: string, email: string): Promise<string> {
  const admin = state.accounts.find((account) => account.email === `admin-${organizationKey}@seed.example`);
  const organization = state.organizations[organizationKey];
  if (admin?.totpSecret == null || organization === undefined) {
    throw new Error(`no seeded admin for ${organizationKey}`);
  }
  const attempt = await api.call<{ login_attempt_token: string }>("POST", "/login", { body: { email: admin.email, password: admin.password } });
  const session = await api.call<{ session_token: string }>("POST", "/login/second-factor", {
    bearer: attempt.login_attempt_token,
    body: { code: await authenticatorCodeFor(admin.totpSecret) },
  });
  const before = await mailbox.count(email);
  await api.call("POST", `/organizations/${organization.id}/invitations`, {
    bearer: session.session_token,
    body: { email, department_id: organization.departmentId, role: "collaborator" },
  });
  return invitationTokenIn(await mailbox.newest(email, before));
}

async function requestAndConfirmEmailCode(page: Page, email: string): Promise<void> {
  const before = await mailbox.count(email);
  await page.getByRole("button", { name: "Enviar código por e-mail" }).click();
  await expect(page.getByText("Digite o código de 6 dígitos que enviamos para o seu e-mail.")).toBeVisible();
  await page.getByRole("textbox", { name: "Código de 6 dígitos" }).fill(codeIn(await mailbox.newest(email, before)));
  await page.getByRole("button", { name: "Confirmar e-mail" }).click();
}

test.describe("invitation acceptance", () => {
  test("a new User accepts, registers the authenticator, then a later invitation joins with the same login", async ({ page }) => {
    const email = `invited-${Date.now()}@seed.example`;
    const token = await invite("alfa", email);

    await page.goto(`/invitations/${token}`);
    await expect(page.getByText("Você foi convidado para")).toBeVisible();
    await expect(page.getByText("Colaborador")).toBeVisible();
    await expect(page.getByText(organizationLabel("alfa"))).toBeVisible();
    await requestAndConfirmEmailCode(page, email);

    await expect(page.getByText("Informe seus dados e crie uma senha de 8 a 128 caracteres.")).toBeVisible();
    await page.getByRole("button", { name: "Continuar" }).click();
    await expect(page.getByRole("alert")).toHaveText("Informe o seu nome completo.");
    await page.getByRole("textbox", { name: "Nome completo" }).fill("Bia Convidada");
    await page.getByRole("textbox", { name: "Cargo" }).fill("Analista");
    await page.getByLabel("Senha").fill("short");
    await page.getByRole("button", { name: "Continuar" }).click();
    await expect(page.getByRole("alert")).toHaveText("A senha precisa ter pelo menos 8 caracteres.");
    await page.getByLabel("Senha").fill(password);
    await page.getByRole("button", { name: "Continuar" }).click();

    await expect(page.getByRole("img", { name: "QR code para o aplicativo autenticador" })).toBeVisible();
    const secret = (await page.getByTestId("manual-key").textContent()) ?? "";
    expect(secret).toMatch(/^[A-Z2-7]{16,}$/);
    await page.getByRole("textbox", { name: "Código de 6 dígitos" }).fill("000000");
    await page.getByRole("button", { name: "Concluir" }).click();
    await expect(page.getByRole("alert")).toHaveText(
      "Código do autenticador incorreto. Confira o código mais recente no aplicativo e tente de novo.",
    );
    await page.getByRole("textbox", { name: "Código de 6 dígitos" }).fill(await authenticatorCodeFor(secret));
    await page.getByRole("button", { name: "Concluir" }).click();
    await expect(page.getByText("Tudo pronto")).toBeVisible();

    const second = await invite("beta", email);
    await page.goto(`/invitations/${second}`);
    await requestAndConfirmEmailCode(page, email);
    await expect(page.getByText("Você já tem uma conta.")).toBeVisible();
    await page.getByRole("textbox", { name: "Nome completo" }).fill("Bia Convidada");
    await page.getByRole("textbox", { name: "Cargo" }).fill("Analista");
    await page.getByLabel("Senha").fill(password);
    await page.getByRole("textbox", { name: "Código do segundo fator (6 dígitos)" }).fill(await authenticatorCodeFor(secret));
    await page.getByRole("button", { name: "Entrar na organização" }).click();
    await expect(page.getByText("Tudo pronto")).toBeVisible();
    await page.getByRole("button", { name: "Ir para o login" }).click();
    await expect(page).toHaveURL(/\/login$/);
  });

  test("a User who picks the email code needs no authenticator", async ({ page }) => {
    const email = `invited-mail-${Date.now()}@seed.example`;
    await page.goto(`/invitations/${await invite("alfa", email)}`);
    await requestAndConfirmEmailCode(page, email);
    await page.getByRole("textbox", { name: "Nome completo" }).fill("Caio");
    await page.getByRole("textbox", { name: "Cargo" }).fill("Gestor");
    await page.getByLabel("Senha").fill(password);
    await page.getByText("Código enviado por e-mail").click();
    await page.getByRole("button", { name: "Continuar" }).click();
    await expect(page.getByText("Tudo pronto")).toBeVisible();
  });

  test("an invitation that was already used says what to do next", async ({ page }) => {
    const email = `invited-used-${Date.now()}@seed.example`;
    const token = await invite("alfa", email);
    await page.goto(`/invitations/${token}`);
    await requestAndConfirmEmailCode(page, email);
    await page.getByRole("textbox", { name: "Nome completo" }).fill("Duda");
    await page.getByRole("textbox", { name: "Cargo" }).fill("Gestor");
    await page.getByLabel("Senha").fill(password);
    await page.getByText("Código enviado por e-mail").click();
    await page.getByRole("button", { name: "Continuar" }).click();
    await expect(page.getByText("Tudo pronto")).toBeVisible();

    await page.goto(`/invitations/${token}`);

    await expect(page.getByText("Convite indisponível")).toBeVisible();
    await expect(page.getByRole("alert")).toContainText("Peça um novo convite");
  });

  test("an unknown invitation says what to do next", async ({ page }) => {
    await page.goto("/invitations/not-a-real-token");
    await expect(page.getByRole("alert")).toContainText("Peça um novo convite");
  });

  test("a wrong email code is explained and the code can be asked for again", async ({ page }) => {
    const email = `invited-wrong-${Date.now()}@seed.example`;
    await page.goto(`/invitations/${await invite("alfa", email)}`);
    await page.getByRole("button", { name: "Enviar código por e-mail" }).click();
    await page.getByRole("textbox", { name: "Código de 6 dígitos" }).fill("12");
    await page.getByRole("button", { name: "Confirmar e-mail" }).click();
    await expect(page.getByRole("alert")).toHaveText("Informe o código de 6 dígitos.");
    await page.getByRole("textbox", { name: "Código de 6 dígitos" }).fill("000000");
    await page.getByRole("button", { name: "Confirmar e-mail" }).click();
    await expect(page.getByRole("alert")).toContainText("Código incorreto");
    await expect(page.getByRole("button", { name: "Enviar outro código" })).toBeVisible();
  });

  test("never sends the invitation token to another page or origin", async ({ page }) => {
    const email = `invited-ref-${Date.now()}@seed.example`;
    const token = await invite("alfa", email);
    const requested: string[] = [];
    page.on("request", (request) => requested.push(request.url()));
    await page.goto(`/invitations/${token}`);
    await expect(page.getByText("Você foi convidado para")).toBeVisible();
    const origin = new URL(page.url()).origin;
    expect(requested.filter((url) => !url.startsWith(origin))).toEqual([]);
    expect(await page.evaluate(() => document.referrer)).toBe("");
  });
});

function organizationLabel(key: string): string {
  return state.organizations[key]?.name ?? key;
}
