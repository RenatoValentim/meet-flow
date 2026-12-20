import { allocate, expect, organizationName, signIn, test } from "./support.ts";

test.describe("sign out", () => {
  test("asks first, and keeps the session when the User cancels", async ({ page }) => {
    await signIn(page, allocate("member"));
    await page.getByRole("button", { name: "Sair" }).click();

    await expect(page.getByRole("alertdialog")).toContainText("Sair da conta?");
    await page.getByRole("alertdialog").getByRole("button", { name: "Cancelar" }).click();

    await expect(page.getByRole("heading", { name: organizationName("alfa") })).toBeVisible();
  });

  test("revokes the session on the server and clears the cookie", async ({ page, context }) => {
    await signIn(page, allocate("member"));
    await expect(page.getByRole("heading", { name: organizationName("alfa") })).toBeVisible();
    const before = (await context.cookies()).find((cookie) => cookie.name === "__Host-meet_flow_session");
    expect(before).toBeDefined();

    await page.getByRole("button", { name: "Sair" }).click();
    await page.getByRole("alertdialog").getByRole("button", { name: "Sair" }).click();

    await expect(page).toHaveURL(/\/login/);
    expect((await context.cookies()).find((cookie) => cookie.name === "__Host-meet_flow_session")).toBeUndefined();
    const replay = await context.request.get("/api/session", { headers: { Cookie: `__Host-meet_flow_session=${before?.value ?? ""}` } });
    expect(replay.status()).toBe(401);
    await page.goto("/");
    await expect(page).toHaveURL(/\/login\?next=%2F$/);
  });

  test("stays signed in and explains when the server cannot be reached", async ({ page }) => {
    await signIn(page, allocate("member"));
    await expect(page.getByRole("heading", { name: organizationName("alfa") })).toBeVisible();
    await page.route("**/api/session", (route) => (route.request().method() === "DELETE" ? route.abort() : route.continue()));

    await page.getByRole("button", { name: "Sair" }).click();
    await page.getByRole("alertdialog").getByRole("button", { name: "Sair" }).click();

    await expect(page.getByRole("alert")).toHaveText("Sem conexão com o servidor. Verifique sua internet e tente de novo.");
    await expect(page.getByRole("heading", { name: organizationName("alfa") })).toBeVisible();
  });

  test("sends a request from another site to the Origin check, not to the session", async ({ page, context }) => {
    await signIn(page, allocate("member"));
    await expect(page.getByRole("heading", { name: organizationName("alfa") })).toBeVisible();

    const forged = await context.request.delete("/api/session", { headers: { Origin: "https://evil.example" } });

    expect(forged.status()).toBe(403);
    expect((await forged.json()) as { error: { code: string } }).toMatchObject({ error: { code: "origin_not_allowed" } });
    await page.reload();
    await expect(page.getByRole("heading", { name: organizationName("alfa") })).toBeVisible();
  });
});
