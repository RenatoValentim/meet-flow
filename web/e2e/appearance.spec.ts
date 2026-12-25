import { allocate, expect, signIn, test } from "./support.ts";
import type { Locator } from "@playwright/test";

const minimumTextContrast = 4.5;

/** The WCAG contrast between an element's text and the first opaque background behind it, through shadow roots. */
function textContrast(text: Locator): Promise<number> {
  return text.evaluate((element) => {
    const canvas = document.createElement("canvas").getContext("2d", { willReadFrequently: true });
    if (canvas === null) {
      throw new Error("no canvas to read colors with");
    }
    const paint = (colors: string[]): number[] => {
      canvas.clearRect(0, 0, 1, 1);
      for (const color of colors) {
        canvas.fillStyle = color;
        canvas.fillRect(0, 0, 1, 1);
      }
      return [...canvas.getImageData(0, 0, 1, 1).data];
    };
    const parentOf = (node: Element): Element | null => {
      const root = node.getRootNode();
      return node.assignedSlot ?? node.parentElement ?? (root instanceof ShadowRoot ? root.host : null);
    };
    const layers: string[] = [];
    let opacity = 1;
    for (let node: Element | null = element; node !== null; node = parentOf(node)) {
      const backdrop = node.shadowRoot?.querySelector("#background-content");
      for (const layer of backdrop == null ? [node] : [backdrop, node]) {
        const color = getComputedStyle(layer).backgroundColor;
        layers.unshift(color);
        if (paint([color])[3] === 255) {
          node = null;
          break;
        }
      }
      if (node === null) {
        break;
      }
      opacity *= Number(getComputedStyle(node).opacity);
    }
    const luminance = (channels: number[]): number => {
      const [red = 0, green = 0, blue = 0] = channels.map((channel) => {
        const value = channel / 255;
        return value <= 0.04045 ? value / 12.92 : ((value + 0.055) / 1.055) ** 2.4;
      });
      return 0.2126 * red + 0.7152 * green + 0.0722 * blue;
    };
    const behind = paint(layers);
    const front = paint([...layers, getComputedStyle(element).color]).map((channel, index) => channel * opacity + (behind[index] ?? 0) * (1 - opacity));
    const [light = 0, dark = 0] = [luminance(front), luminance(behind)].sort((a, b) => b - a);
    return (light + 0.05) / (dark + 0.05);
  });
}

const box = async (element: Locator) => {
  const bounds = await element.boundingBox();
  if (bounds === null) {
    throw new Error("the element is not on the screen");
  }
  return bounds;
};

for (const colorScheme of ["light", "dark"] as const) {
  test.describe(`on a phone in ${colorScheme} mode`, () => {
    test.use({ colorScheme });

    test("text is readable on the page and on the cards", async ({ page }) => {
      await page.goto("/login");
      await expect.poll(() => textContrast(page.getByText("Use o e-mail e a senha da sua conta."))).toBeGreaterThanOrEqual(minimumTextContrast);

      await signIn(page, allocate("member"));
      await expect.poll(() => textContrast(page.getByText("Reunião gravada com lacuna"))).toBeGreaterThanOrEqual(minimumTextContrast);
      await expect.poll(() => textContrast(page.getByText("Sem data marcada").first())).toBeGreaterThanOrEqual(minimumTextContrast);
      await expect.poll(() => textContrast(page.getByText("Gravada", { exact: true }).first())).toBeGreaterThanOrEqual(minimumTextContrast);
    });
  });
}

test("cards and full-width buttons share the same edges", async ({ page }) => {
  await page.goto("/login");
  const button = await box(page.getByRole("button", { name: "Continuar" }));
  const card = await box(page.locator("ion-list").first());

  expect(Math.abs(card.x - button.x)).toBeLessThanOrEqual(1);
  expect(Math.abs(card.width - button.width)).toBeLessThanOrEqual(1);
});

for (const { device, chosen, option } of [
  { device: "light", chosen: "dark", option: "Escuro" },
  { device: "dark", chosen: "light", option: "Claro" },
] as const) {
  test.describe(`on a phone in ${device} mode`, () => {
    test.use({ colorScheme: device });

    test(`the User can choose the ${chosen} theme and keeps it after opening the app again`, async ({ page }) => {
      const palette = page.locator("html.ion-palette-dark");
      const darkPalettes = chosen === "dark" ? 1 : 0;
      await signIn(page, allocate("member"));
      await expect(palette).toHaveCount(1 - darkPalettes);

      await page.locator("ion-select", { hasText: "Automático" }).click();
      await page.getByRole("radio", { name: option, exact: true }).click();

      await expect(palette).toHaveCount(darkPalettes);
      await expect.poll(() => textContrast(page.getByText("Reunião gravada com lacuna"))).toBeGreaterThanOrEqual(minimumTextContrast);
      await expect.poll(() => textContrast(page.getByText("Sem data marcada").first())).toBeGreaterThanOrEqual(minimumTextContrast);

      await page.reload();
      await expect(page.getByText("Reunião gravada com lacuna")).toBeVisible();
      await expect(palette).toHaveCount(darkPalettes);
    });
  });
}
