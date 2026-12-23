import { allocate, expect, signIn, test } from "./support.ts";

test.describe("iOS install page", () => {
  test.skip(({ browserName }) => browserName !== "webkit", "the install page is for iPhone emulation only");

  test("invites an iPhone browser tab to install, and the page explains how", async ({ page }) => {
    await page.goto("/login");
    const banner = page.getByRole("region", { name: "Instalar no iPhone" });
    await expect(banner).toBeVisible();
    await banner.getByRole("button", { name: "Ver como instalar" }).click();

    await expect(page).toHaveURL(/\/install$/);
    await expect(page.getByRole("heading", { name: "Instalar no iPhone", level: 1 })).toBeVisible();
    await expect(page.getByText("Adicionar à Tela de Início", { exact: false }).first()).toBeVisible();
  });

  test("can be dismissed and reopened from the menu", async ({ page }) => {
    await signIn(page, allocate("member"));
    const banner = page.getByRole("region", { name: "Instalar no iPhone" });
    await expect(banner).toBeVisible();
    await banner.getByRole("button", { name: "Dispensar" }).click();
    await expect(banner).toHaveCount(0);

    await page.reload();
    await expect(page.getByRole("button", { name: "Sair" })).toBeVisible();
    await expect(banner).toHaveCount(0);

    await page.getByRole("button", { name: "Como instalar" }).click();
    await expect(page.getByRole("heading", { name: "Instalar no iPhone", level: 1 })).toBeVisible();
  });

  test("stays away when the app runs from the Home Screen", async ({ page }) => {
    await page.addInitScript(() => {
      Object.defineProperty(navigator, "standalone", { value: true });
    });
    await page.goto("/login");
    await expect(page.getByRole("button", { name: "Continuar" })).toBeVisible();
    await expect(page.getByRole("region", { name: "Instalar no iPhone" })).toHaveCount(0);
  });
});

test.describe("install invitation on other devices", () => {
  test("is not shown on Android", async ({ page, browserName }) => {
    test.skip(browserName !== "chromium", "Android emulation only");
    await page.goto("/login");
    await expect(page.getByRole("button", { name: "Continuar" })).toBeVisible();
    await expect(page.getByRole("region", { name: "Instalar no iPhone" })).toHaveCount(0);
  });
});
