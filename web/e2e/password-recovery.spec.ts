import type { Page } from "@playwright/test";
import { recoveryTokenIn } from "../seed/mailbox.ts";
import type { SeedAccount } from "../seed/state.ts";
import { allocate, authenticatorCode, emailedCode, expect, fillCode, fillCredentials, mailbox, organizationName, test } from "./support.ts";

const newPassword = "a brand new passphrase 77";

async function requestLink(page: Page, account: SeedAccount): Promise<string> {
  const before = await mailbox.count(account.email);
  await page.goto("/login");
  await page.getByRole("link", { name: "Esqueci minha senha" }).click();
  await expect(page.getByRole("banner").getByText("Recuperar a senha")).toBeVisible();
  await page.getByRole("textbox", { name: "E-mail" }).last().fill(account.email);
  await page.getByRole("button", { name: "Enviar link" }).last().click();
  await expect(page.getByText("um link de recuperação está a caminho")).toBeVisible();
  return `/password-recovery/${recoveryTokenIn(await mailbox.newest(account.email, before))}`;
}

async function setPassword(page: Page, password: string, code: string): Promise<void> {
  await page.getByLabel("Nova senha").fill(password);
  await page.getByRole("textbox", { name: "Código de 6 dígitos" }).fill(code);
  await page.getByRole("button", { name: "Salvar nova senha" }).click();
}

async function signInWith(page: Page, account: SeedAccount, password: string): Promise<void> {
  await page.goto("/login");
  await fillCredentials(page, account.email, password);
  await fillCode(page, await authenticatorCode(account));
  await expect(page.getByRole("heading", { name: organizationName("alfa") })).toBeVisible();
}

test.describe("password recovery", () => {
  test.setTimeout(150_000);

  test("recovers a password from the sign-in page, signs in with it, and the link works once", async ({ page, context }) => {
    const account = allocate("member");
    const link = await requestLink(page, account);

    await page.goto(link);
    await setPassword(page, newPassword, await authenticatorCode(account));
    await expect(page.getByRole("banner").getByText("Senha trocada")).toBeVisible();

    await page.goto(link);
    await expect(page.getByRole("banner").getByText("Este link não funciona mais")).toBeVisible();
    await expect(page.getByRole("alert")).toContainText("Ele expirou ou já foi usado. Peça um novo link");
    await page.getByRole("link", { name: "Pedir novo link" }).click();
    await expect(page.getByRole("banner").getByText("Recuperar a senha")).toBeVisible();

    await signInWith(page, account, newPassword);
    await context.clearCookies();

    const restore = await requestLink(page, account);
    await page.goto(restore);
    await setPassword(page, account.password, await authenticatorCode(account));
    await expect(page.getByRole("banner").getByText("Senha trocada")).toBeVisible();
    await signInWith(page, account, account.password);
  });

  test("explains a wrong code and a weak password without losing the form", async ({ page }) => {
    const account = allocate("member");
    await page.goto(await requestLink(page, account));

    await setPassword(page, "short", "123456");
    await expect(page.getByRole("alert")).toHaveText("A senha precisa ter pelo menos 8 caracteres.");
    await setPassword(page, "a sturdy passphrase 42", "000000");
    await expect(page.getByRole("alert")).toHaveText("Código incorreto. Confira o código mais recente e tente de novo.");
    await page.getByRole("textbox", { name: "Código de 6 dígitos" }).fill("12");
    await page.getByRole("button", { name: "Salvar nova senha" }).click();
    await expect(page.getByRole("alert")).toHaveText("Informe o código de 6 dígitos.");
    await expect(page.getByLabel("Nova senha")).toBeVisible();
  });

  test("tells a link that never existed to ask for a new one", async ({ page }) => {
    await page.goto("/password-recovery/not-a-real-link");

    await expect(page.getByRole("banner").getByText("Este link não funciona mais")).toBeVisible();
  });

  test("answers the same way for an email with no account", async ({ page }) => {
    await page.goto("/password-recovery");
    await page.getByRole("button", { name: "Enviar link" }).click();
    await expect(page.getByRole("alert")).toHaveText("Informe o seu e-mail.");

    await page.getByRole("textbox", { name: "E-mail" }).fill(`nobody-${Date.now()}@seed.example`);
    await page.getByRole("button", { name: "Enviar link" }).click();

    await expect(page.getByText("um link de recuperação está a caminho")).toBeVisible();
  });

  test("tells the User to check the connection when the request cannot be sent", async ({ page }) => {
    await page.route("**/api/password-recovery", (route) => route.abort());
    await page.goto("/password-recovery");

    await page.getByRole("textbox", { name: "E-mail" }).fill("ana@seed.example");
    await page.getByRole("button", { name: "Enviar link" }).click();

    await expect(page.getByRole("alert")).toHaveText("Sem conexão com o servidor. Verifique sua internet e tente de novo.");
  });

  test("replaces a lost second factor: new authenticator, confirmed with its first code", async ({ page, context }) => {
    const account = allocate("emailcode");
    const link = await requestLink(page, account);

    await page.goto(link);
    await page.getByRole("button", { name: "Perdi o acesso ao meu autenticador" }).click();
    await page.getByLabel("Nova senha").fill(account.password);
    await page.getByRole("radio", { name: "Aplicativo autenticador" }).click();
    await page.getByRole("button", { name: "Continuar" }).click();
    await expect(page.getByRole("banner").getByText("Cadastre o novo autenticador")).toBeVisible();
    const key = (await page.getByTestId("setup-key").textContent()) ?? "";
    expect(key).toMatch(/^[A-Z2-7]+$/);

    const enrolled = { ...account, totpSecret: key };
    await page.getByRole("textbox", { name: "Código de 6 dígitos" }).fill("000000");
    await page.getByRole("button", { name: "Confirmar" }).click();
    await expect(page.getByRole("alert")).toHaveText("Código incorreto. Confira o código mais recente e tente de novo.");
    await page.getByRole("textbox", { name: "Código de 6 dígitos" }).fill(await authenticatorCode(enrolled));
    await page.getByRole("button", { name: "Confirmar" }).click();
    await expect(page.getByRole("banner").getByText("Senha trocada")).toBeVisible();
    await signInWith(page, enrolled, account.password);
    await context.clearCookies();

    const back = await requestLink(page, account);
    await page.goto(back);
    await page.getByRole("button", { name: "Perdi o acesso ao meu autenticador" }).click();
    await page.getByLabel("Nova senha").fill(account.password);
    await page.getByRole("radio", { name: "E-mail" }).click();
    await page.getByRole("button", { name: "Continuar" }).click();
    await expect(page.getByRole("banner").getByText("Senha trocada")).toBeVisible();
    const before = await mailbox.count(account.email);
    await page.goto("/login");
    await fillCredentials(page, account.email, account.password);
    await fillCode(page, await emailedCode(account, before));
    await expect(page.getByRole("heading", { name: organizationName("alfa") })).toBeVisible();
  });
});
