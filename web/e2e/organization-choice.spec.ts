import { allocate, expect, organizationName, signIn, test } from "./support.ts";

test.describe("Organization choice", () => {
  test("asks a member of two Organizations to choose, and lets them change later", async ({ page }) => {
    await signIn(page, allocate("multi"));

    await expect(page.getByRole("banner").getByText("Escolha a organização")).toBeVisible();
    await expect(page.getByText(organizationName("alfa"))).toBeVisible();
    await expect(page.getByText(organizationName("beta"))).toBeVisible();

    await page.getByRole("button", { name: organizationName("beta") }).click();
    await expect(page.getByRole("heading", { name: organizationName("beta") })).toBeVisible();

    await page.getByRole("button", { name: "Trocar de organização" }).click();
    await page.getByRole("button", { name: organizationName("alfa") }).click();
    await expect(page.getByRole("heading", { name: organizationName("alfa") })).toBeVisible();
  });

  test("does not offer a change to a member of one Organization", async ({ page }) => {
    await signIn(page, allocate("member"));

    await expect(page.getByRole("heading", { name: organizationName("alfa") })).toBeVisible();
    await expect(page.getByRole("button", { name: "Trocar de organização" })).toHaveCount(0);
  });

  test("keeps the list and explains when the API refuses the choice", async ({ page }) => {
    await signIn(page, allocate("multi"));
    await expect(page.getByRole("banner").getByText("Escolha a organização")).toBeVisible();
    await page.route("**/api/session/active-organization", (route) =>
      route.fulfill({
        status: 404,
        contentType: "application/json",
        body: JSON.stringify({ error: { code: "organization_not_found", message: "Not found" } }),
      }),
    );

    await page.getByRole("button", { name: organizationName("alfa") }).click();

    await expect(page.getByRole("alert")).toHaveText(
      "Não foi possível abrir essa organização. Escolha outra da lista ou entre de novo.",
    );
    await expect(page.getByRole("banner").getByText("Escolha a organização")).toBeVisible();
  });

  test("keeps a member of two Organizations on the choice until they choose", async ({ page }) => {
    await signIn(page, allocate("multi"));
    await expect(page.getByRole("banner").getByText("Escolha a organização")).toBeVisible();

    await page.goto("/");

    await expect(page.getByRole("banner").getByText("Escolha a organização")).toBeVisible();
  });
});
