import { allocate, expect, organizationName, signIn, test } from "./support.ts";

test.describe("installable app", () => {
  test("publishes a manifest with the app's name and icons", async ({ page, request }) => {
    await page.goto("/login");
    const href = await page.locator('link[rel="manifest"]').getAttribute("href");
    const manifest = (await (await request.get(href ?? "/manifest.webmanifest")).json()) as {
      name: string;
      display: string;
      lang: string;
      icons: { sizes: string }[];
    };

    expect(manifest).toMatchObject({ name: "Meet Flow", display: "standalone", lang: "pt-BR" });
    expect(manifest.icons.map((icon) => icon.sizes)).toContain("512x512");
  });

  test("caches only the app shell, never API responses", async ({ page }) => {
    await page.goto("/login");
    await page.evaluate(() => navigator.serviceWorker.ready.then(() => undefined));
    await signIn(page, allocate("member"));
    await expect(page.getByRole("heading", { name: organizationName("alfa") })).toBeVisible();
    await page.reload();
    await expect(page.getByRole("heading", { name: organizationName("alfa") })).toBeVisible();

    const cached = await page.evaluate(async () => {
      const urls: string[] = [];
      for (const name of await caches.keys()) {
        for (const request of await (await caches.open(name)).keys()) {
          urls.push(new URL(request.url).pathname);
        }
      }
      return urls;
    });

    expect(cached.length).toBeGreaterThan(0);
    expect(cached.filter((path) => path.startsWith("/api"))).toEqual([]);
    expect(cached.every((path) => path === "/" || path === "/index.html" || /\.(js|css|svg|png|woff2|webmanifest)$/.test(path))).toBe(true);
  });
});
