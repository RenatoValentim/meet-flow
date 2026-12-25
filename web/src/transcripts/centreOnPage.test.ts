import { afterEach, describe, expect, it } from "vitest";
import { centreOnPage } from "./centreOnPage.ts";

const at = (top: number, height: number) => ({ top, height }) as DOMRect;

function pageWith(turnGrowsBy: number) {
  let scrolled = 0;
  let growth = 0;
  const scroller = document.createElement("div");
  scroller.getBoundingClientRect = () => at(100, 600);
  scroller.scrollBy = (options?: number | ScrollToOptions) => {
    scrolled += typeof options === "object" ? (options.top ?? 0) : 0;
    growth = turnGrowsBy;
  };
  const content = Object.assign(document.createElement("ion-content"), { getScrollElement: () => Promise.resolve(scroller) });
  const target = document.createElement("mark");
  target.getBoundingClientRect = () => at(5000 + growth - scrolled, 20);
  content.append(target);
  document.body.append(content);
  return target;
}

describe("centreOnPage", () => {
  afterEach(() => document.body.replaceChildren());

  it("puts the target in the middle of the page content", async () => {
    const target = pageWith(0);
    await centreOnPage(target);
    expect(target.getBoundingClientRect().top).toBe(390);
  });

  it("stays in the middle when the turns above turn out taller than expected", async () => {
    const target = pageWith(700);
    await centreOnPage(target);
    expect(target.getBoundingClientRect().top).toBe(390);
  });

  it("does nothing outside a page", async () => {
    await expect(centreOnPage(document.createElement("mark"))).resolves.toBeUndefined();
  });
});
