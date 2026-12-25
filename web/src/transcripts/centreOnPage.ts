const settlingFrames = 6;
const pageContent = "ion-content";

const middle = (element: Element): number => {
  const { top, height } = element.getBoundingClientRect();
  return top + height / 2;
};

const nextFrame = () => new Promise((resolve) => requestAnimationFrame(resolve));

/**
 * Scrolls the content of the page, and nothing around it, until `target` is in the middle. Turns get their real
 * height only once they come near the screen, so it corrects the position while that happens.
 */
export async function centreOnPage(target: Element): Promise<void> {
  const scroller = await target.closest<HTMLIonContentElement>(pageContent)?.getScrollElement();
  if (scroller === undefined) {
    return;
  }
  for (let frame = 0; frame < settlingFrames && target.isConnected; frame += 1) {
    scroller.scrollBy({ top: middle(target) - middle(scroller), behavior: "instant" });
    await nextFrame();
  }
}
