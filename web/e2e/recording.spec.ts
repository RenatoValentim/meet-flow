import { expect, test } from "./support.ts";
import { confirmNotice, controls, noticeText, openNewMeeting, startRecording } from "./recordingFlow.ts";
import { heldWakeLocks, installFakeMicrophone, installFakeWakeLock, installLowStorage, liveTracks } from "./fakeMicrophone.ts";

test.describe("recording controls", () => {
  test("shows the notice and what is needed, tests the microphone, then starts, pauses, resumes, and ends", async ({ page }) => {
    await installFakeMicrophone(page);
    await installFakeWakeLock(page);
    await openNewMeeting(page);

    await expect(page.getByText("Para começar: leia o aviso")).toBeVisible();
    await expect(page.getByText(noticeText)).toBeVisible();
    await expect(page.getByRole("button", { name: "Iniciar gravação" })).toBeDisabled();

    await confirmNotice(page);
    await expect(page.getByRole("button", { name: "Iniciar gravação" })).toBeDisabled();
    await page.getByRole("button", { name: "Testar microfone" }).click();
    await expect(page.getByText("Microfone pronto.")).toBeVisible();
    await expect(page.getByRole("meter", { name: "Nível do microfone" })).toBeVisible();
    await expect.poll(() => page.getByRole("meter").getAttribute("aria-valuenow").then(Number)).toBeGreaterThan(0);

    await page.getByRole("button", { name: "Iniciar gravação" }).click();
    await expect(controls(page).getByRole("heading", { name: "Gravando" })).toBeVisible();
    await expect(page.getByText(/Mantenha este aplicativo aberto/)).toBeVisible();
    await expect(page.getByRole("timer")).toHaveText(/^0:0\d$/);
    await expect.poll(() => page.getByRole("timer").textContent(), { timeout: 10_000 }).toMatch(/^0:0[3-9]$/);
    await expect.poll(() => heldWakeLocks(page)).toBe(1);
    await expect.poll(() => liveTracks(page)).toBe(1);

    await page.getByRole("button", { name: "Pausar" }).click();
    await expect(controls(page).getByRole("heading", { name: "Gravação em pausa" })).toBeVisible();
    await expect.poll(() => liveTracks(page)).toBe(0);
    await expect.poll(() => heldWakeLocks(page)).toBe(0);
    await expect(page.getByText(/Mantenha este aplicativo aberto/)).toBeVisible();

    await page.getByRole("button", { name: "Retomar" }).click();
    await expect(controls(page).getByRole("heading", { name: "Gravando" })).toBeVisible();
    await expect.poll(() => liveTracks(page)).toBe(1);
    await expect.poll(() => heldWakeLocks(page)).toBe(1);

    await page.getByRole("button", { name: "Encerrar gravação" }).click();
    await page.getByRole("alertdialog").getByRole("button", { name: "Encerrar gravação" }).click();
    await expect(page.getByText(/Gravação encerrada/)).toBeVisible();
    await expect.poll(() => liveTracks(page)).toBe(0);
    await expect.poll(() => heldWakeLocks(page)).toBe(0);
  });

  test("shows the whole consent statement on a phone screen", async ({ page }) => {
    await installFakeMicrophone(page);
    await openNewMeeting(page);

    const statement = page.getByText(/Li o aviso e confirmo/);
    await expect(statement).toBeVisible();
    const overflow = await statement.evaluate((element) => {
      const text = document.createRange();
      text.selectNodeContents(element);
      return text.getBoundingClientRect().right - document.documentElement.clientWidth;
    });
    expect(overflow).toBeLessThanOrEqual(0);
  });

  test("explains how to allow a denied microphone and does not start", async ({ page }) => {
    await installFakeMicrophone(page, "denied");
    await installLowStorage(page);
    await openNewMeeting(page);

    await expect(page.getByRole("alert").filter({ hasText: "menos de 100 MB" })).toBeVisible();
    await confirmNotice(page);
    await page.getByRole("button", { name: "Testar microfone" }).click();

    await expect(page.getByRole("alert").filter({ hasText: "acesso ao microfone foi negado" })).toContainText("permita o acesso");
    await expect(page.getByRole("button", { name: "Iniciar gravação" })).toBeDisabled();
    await expect(page.getByRole("button", { name: "Testar de novo" })).toBeVisible();
  });

  test("stops the microphone when the User leaves the screen", async ({ page }) => {
    await installFakeMicrophone(page);
    await installFakeWakeLock(page);
    await openNewMeeting(page);
    await startRecording(page);
    await expect.poll(() => liveTracks(page)).toBe(1);

    await page.getByRole("button", { name: "Voltar" }).click();

    await expect(page.getByRole("button", { name: "Nova reunião" })).toBeVisible();
    await expect.poll(() => liveTracks(page)).toBe(0);
    await expect.poll(() => heldWakeLocks(page)).toBe(0);
  });

  test("warns at 1 hour 20 minutes and follows the server's deadline", async ({ page }) => {
    await installFakeMicrophone(page);
    const nineMinutes = 9 * 60_000;
    await page.route(/\/api\/organizations\/[^/]+\/meetings\/[^/]+$/, async (route) => {
      if (route.request().method() !== "GET") {
        return route.continue();
      }
      const response = await route.fetch();
      const meeting = (await response.json()) as Record<string, unknown>;
      if (meeting["status"] === "recording") {
        meeting["recording_deadline"] = new Date(Date.now() + nineMinutes).toISOString();
      }
      return route.fulfill({ response, json: meeting });
    });
    await openNewMeeting(page);

    await startRecording(page);

    await expect(page.getByRole("alert").filter({ hasText: "limite de 1 h 30" })).toBeVisible();
    await expect(page.getByRole("timer")).toHaveText(/^1:21:0\d$/);
  });
});
