import type { BrowserContextOptions, Page } from "@playwright/test";
import {
  installFakeMicrophone,
  installFakeWakeLock,
  liveTracks,
} from "./fakeMicrophone.ts";
import { blockChunkUploads, controls, localAudio, startRecording } from "./recordingFlow.ts";
import { allocate, expect, signIn, test } from "./support.ts";

const settle = { timeout: 45_000 };
async function createMeeting(page: Page): Promise<string> {
  await page.getByRole("button", { name: "Nova reunião" }).click();
  await page
    .getByRole("textbox", { name: "Título" })
    .fill(`Continuação ${Date.now()}`);
  await page.getByRole("button", { name: "Criar reunião" }).click();
  await expect(page).toHaveURL(/\/meetings\/(?!new)[^/]+$/);
  return new URL(page.url()).pathname;
}

const takeOverButton = (page: Page) =>
  page.getByRole("button", { name: "Continuar gravação neste aparelho" });

test.describe("continuing a recording on another phone", () => {
  test.setTimeout(180_000);
  test.use({ serviceWorkers: "block" });

  test("the new phone records, uploads and finishes, the old phone stops and says why, and the meeting shows the gap (LOC-3)", async ({
    page,
    browser,
  }, testInfo) => {
    await installFakeMicrophone(page);
    await installFakeWakeLock(page);
    const organizer = allocate("member");
    await signIn(page, organizer);
    const meetingPath = await createMeeting(page);
    const reconnectOldPhone = await blockChunkUploads(page.context());
    await startRecording(page);
    await page.waitForTimeout(6000);

    const second = await browser.newContext(testInfo.project.use as BrowserContextOptions);
    try {
      const other = await second.newPage();
      await installFakeMicrophone(other);
      await installFakeWakeLock(other);
      await signIn(other, organizer);
      await expect(
        other.getByRole("button", { name: "Nova reunião" }),
      ).toBeVisible(settle);
      await other.goto(meetingPath);
      await expect(takeOverButton(other)).toBeVisible();
      await expect(takeOverButton(page)).toHaveCount(0);

      await takeOverButton(other).click();
      await other
        .getByRole("alertdialog")
        .getByRole("button", { name: "Continuar gravação neste aparelho" })
        .click();
      await expect(
        controls(other).getByRole("heading", { name: "Gravando" }),
      ).toBeVisible();
      await expect.poll(() => liveTracks(other)).toBe(1);
      await reconnectOldPhone();

      await expect(
        page.getByRole("heading", {
          name: "A gravação continua em outro aparelho",
        }),
      ).toBeVisible(settle);
      await expect(
        page.getByText(/Outro aparelho assumiu esta gravação/),
      ).toBeVisible();
      await expect.poll(() => liveTracks(page)).toBe(0);
      await expect
        .poll(() => localAudio(page))
        .toEqual({ recordings: 0, chunks: 0 });

      await other.waitForTimeout(6000);
      await expect
        .poll(async () => (await localAudio(other)).chunks, settle)
        .toBe(0);
      await expect(
        controls(other).getByRole("heading", { name: "Gravando" }),
      ).toBeVisible();

      await other.getByRole("button", { name: "Encerrar gravação" }).click();
      await other
        .getByRole("alertdialog")
        .getByRole("button", { name: "Encerrar gravação" })
        .click();
      await expect(
        other.getByText("Gravação encerrada. Todo o áudio foi enviado."),
      ).toBeVisible(settle);
      await expect(
        other.getByRole("heading", { name: "Gravada", exact: true }),
      ).toBeVisible(settle);
      await expect(
        other.getByText("Trechos sem áudio, contados a partir do início da gravação:"),
      ).toBeVisible();
      await expect(other.getByText("Nenhuma lacuna")).toHaveCount(0);
      await expect(
        other.getByRole("button", { name: "Ouvir trecho 1" }),
      ).toBeVisible();
    } finally {
      await second.close();
    }
  });
});
