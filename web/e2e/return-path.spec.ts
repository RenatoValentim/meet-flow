import type { Page } from "@playwright/test";
import { allocate, authenticatorCode, expect, fillCode, fillCredentials, organizationName, test } from "./support.ts";

async function signInFromCurrentPage(page: Page): Promise<void> {
  const account = allocate("member");
  await fillCredentials(page, account.email, account.password);
  await fillCode(page, await authenticatorCode(account));
}

test.describe("return path after sign in", () => {
  test("sends a visitor to the login page and back to the page they asked for", async ({ page }) => {
    await page.goto("/organization");

    await expect(page).toHaveURL(/\/login\?next=%2Forganization$/);
    await signInFromCurrentPage(page);

    await expect(page).toHaveURL(/\/organization$/);
    await expect(page.getByText(organizationName("alfa"))).toBeVisible();
  });

  for (const hostile of ["https://evil.example/steal", "//evil.example", "/\\evil.example", "javascript:alert(1)"]) {
    test(`ignores ${hostile} as a return path`, async ({ page }) => {
      await page.goto(`/login?next=${encodeURIComponent(hostile)}`);

      await signInFromCurrentPage(page);

      await expect(page.getByRole("heading", { name: organizationName("alfa") })).toBeVisible();
      expect(new URL(page.url()).origin).toBe(new URL(process.env["WEB_ORIGIN"] ?? "https://localhost:5173").origin);
      expect(new URL(page.url()).pathname).toBe("/");
    });
  }
});
