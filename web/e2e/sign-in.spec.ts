import { allocate, authenticatorCode, emailedCode, expect, fillCode, fillCredentials, mailbox, organizationName, signIn, test } from "./support.ts";

test.describe("sign in", () => {
  test("signs in with the authenticator code and stays signed in after a reload", async ({ page, context }) => {
    const account = allocate("member");

    await signIn(page, account);

    await expect(page.getByRole("heading", { name: organizationName("alfa") })).toBeVisible();
    await expect(page.getByRole("button", { name: "Nova reunião" })).toBeVisible();
    await page.reload();
    await expect(page.getByRole("heading", { name: organizationName("alfa") })).toBeVisible();

    const cookies = await context.cookies();
    const session = cookies.find((cookie) => cookie.name === "__Host-meet_flow_session");
    expect(session).toMatchObject({ httpOnly: true, secure: true, sameSite: "Strict", path: "/" });
    expect(await page.evaluate(() => document.cookie)).toBe("");
    const stored = await page.evaluate(() => JSON.stringify(Object.entries(localStorage)) + JSON.stringify(Object.entries(sessionStorage)));
    expect(stored).not.toContain(session?.value ?? "no cookie");
  });

  test("signs in with a code sent by email", async ({ page }) => {
    const account = allocate("emailcode");
    const before = await mailbox.count(account.email);

    await page.goto("/login");
    await fillCredentials(page, account.email, account.password);
    await expect(page.getByText("Enviamos um código de 6 dígitos para o seu e-mail.")).toBeVisible();
    await fillCode(page, await emailedCode(account, before));

    await expect(page.getByRole("heading", { name: organizationName("alfa") })).toBeVisible();
  });

  test("explains a wrong password and keeps the form", async ({ page }) => {
    await page.goto("/login");

    await fillCredentials(page, `nobody-${Date.now()}@seed.example`, "not the password");

    await expect(page.getByRole("alert")).toHaveText("E-mail ou senha incorretos. Confira os dados e tente de novo.");
    await expect(page.getByRole("textbox", { name: "E-mail" })).toBeVisible();
  });

  test("explains a wrong code, then accepts the right one", async ({ page }) => {
    const account = allocate("member");
    await page.goto("/login");
    await fillCredentials(page, account.email, account.password);

    await fillCode(page, "000000");

    await expect(page.getByRole("alert")).toHaveText("Código incorreto. Confira o código mais recente e tente de novo.");
    await fillCode(page, await authenticatorCode(account));
    await expect(page.getByRole("heading", { name: organizationName("alfa") })).toBeVisible();
  });

  test("says what is missing before calling the server", async ({ page }) => {
    await page.goto("/login");
    await page.getByRole("button", { name: "Continuar" }).click();
    await expect(page.getByRole("alert")).toHaveText("Informe o seu e-mail.");

    await page.getByRole("textbox", { name: "E-mail" }).fill("ana@seed.example");
    await page.getByRole("button", { name: "Continuar" }).click();
    await expect(page.getByRole("alert")).toHaveText("Informe a sua senha.");
  });

  test("asks for six digits before confirming the code", async ({ page }) => {
    const account = allocate("member");
    await page.goto("/login");
    await fillCredentials(page, account.email, account.password);

    await fillCode(page, "123");

    await expect(page.getByRole("alert")).toHaveText("Informe o código de 6 dígitos.");
  });

  test("goes back from the code step to the credentials", async ({ page }) => {
    const account = allocate("member");
    await page.goto("/login");
    await fillCredentials(page, account.email, account.password);

    await page.getByRole("button", { name: "Voltar" }).click();

    await expect(page.getByRole("textbox", { name: "E-mail" })).toBeVisible();
  });

  test("tells the User to check the connection when the server cannot be reached", async ({ page }) => {
    await page.route("**/api/login", (route) => route.abort());
    await page.goto("/login");

    await fillCredentials(page, "ana@seed.example", "any password");

    await expect(page.getByRole("alert")).toHaveText("Sem conexão com o servidor. Verifique sua internet e tente de novo.");
  });

  test("tells the User how long to wait when the API limits attempts", async ({ page }) => {
    await page.route("**/api/login", (route) =>
      route.fulfill({
        status: 429,
        headers: { "Retry-After": "600", "Content-Type": "application/json" },
        body: JSON.stringify({ error: { code: "too_many_attempts", message: "Too many" } }),
      }),
    );
    await page.goto("/login");

    await fillCredentials(page, "ana@seed.example", "any password");

    await expect(page.getByRole("alert")).toHaveText("Muitas tentativas. Aguarde 10 minutos e tente de novo.");
  });
});
