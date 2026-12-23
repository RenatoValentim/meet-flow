import { expect, test } from "./support.ts";

test.describe("security headers (D14)", () => {
  for (const path of ["/", "/login", "/invitations/some-token"]) {
    test(`${path} carries the headers`, async ({ page }) => {
      const response = await page.goto(path);
      const headers = response?.headers() ?? {};
      const policy = headers["content-security-policy"] ?? "";

      expect(policy).toContain("default-src 'self'");
      expect(policy).toContain("script-src 'self'");
      expect(policy).toContain("connect-src 'self'");
      expect(policy).toContain("media-src 'self' blob:");
      expect(policy).toContain("frame-ancestors 'none'");
      expect(policy).not.toMatch(/script-src[^;]*unsafe-inline/);
      expect(headers["referrer-policy"]).toBe("no-referrer");
      expect(headers["permissions-policy"]).toBe("microphone=(self)");
      expect(headers["x-content-type-options"]).toBe("nosniff");
    });
  }

  test("loads nothing from another origin", async ({ page, baseURL }) => {
    const foreign: string[] = [];
    page.on("request", (request) => {
      if (!request.url().startsWith(baseURL ?? "") && !request.url().startsWith("data:") && !request.url().startsWith("blob:")) {
        foreign.push(request.url());
      }
    });

    await page.goto("/login");
    await expect(page.getByRole("textbox", { name: "E-mail" })).toBeVisible();

    expect(foreign).toEqual([]);
  });

  test("answers API errors as JSON and never as the app shell", async ({ request }) => {
    const response = await request.get("/api/session");
    expect(response.status()).toBe(401);
    expect(response.headers()["content-type"]).toContain("application/json");
  });
});
