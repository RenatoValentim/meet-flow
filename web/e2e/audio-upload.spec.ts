import type { Page } from "@playwright/test";
import { installFakeMicrophone, installFakeWakeLock, interruptMicrophone, liveTracks } from "./fakeMicrophone.ts";
import { blockChunkUploads, controls, localAudio, openNewMeeting, startRecording } from "./recordingFlow.ts";
import { expect, test } from "./support.ts";

const progress = /^Enviando \d+ de \d+$/;
const settle = { timeout: 45_000 };

async function endRecording(page: Page): Promise<void> {
  await page.getByRole("button", { name: "Encerrar gravação" }).click();
  await page.getByRole("alertdialog").getByRole("button", { name: "Encerrar gravação" }).click();
  await expect(page.getByText(/Gravação encerrada/)).toBeVisible();
}

async function recordFor(page: Page, seconds: number): Promise<void> {
  const elapsed = async () => {
    const [minutes = 0, secs = 0] = ((await page.getByRole("timer").textContent()) ?? "0:00").split(":").map(Number);
    return minutes * 60 + secs;
  };
  await expect.poll(elapsed, { timeout: 60_000 }).toBeGreaterThanOrEqual(seconds);
}

async function expectTurnPlays(page: Page, browserName: string): Promise<void> {
  const transcript = page.getByRole("region", { name: "Transcrição" });
  const turn = transcript.getByRole("button", { name: /^Voz [A-C]/ }).last();
  await expect(turn).toBeVisible(settle);
  await expect(transcript.getByText(/Texto automático, ainda não revisado/)).toBeVisible();
  await expect(transcript.getByText(/^Sem áudio de/)).toBeVisible();
  await turn.click();
  if (browserName === "chromium") {
    const player = transcript.locator("audio");
    await expect.poll(() => player.evaluate((audio: HTMLAudioElement) => !audio.paused && audio.currentTime > 0), settle).toBe(true);
  } else {
    await expect(transcript.getByRole("alert")).toContainText("não conseguiu tocar", settle);
  }
}

async function discardEverything(page: Page): Promise<void> {
  await page.getByRole("button", { name: "Descartar áudio" }).click();
  const form = page.getByRole("form", { name: "Descartar o áudio" });
  await expect(form.getByRole("button", { name: "Escolha o que apagar" })).toBeDisabled();
  await form.getByRole("radio", { name: "O áudio e o texto" }).check();
  await form.getByRole("button", { name: "Apagar o áudio e o texto" }).click();
  await expect(page.getByText("O áudio e o texto foram apagados.")).toBeVisible();
  await page.reload();
  await expect(page.getByText("Descartado por quem organizou a reunião")).toBeVisible();
  await expect(page.getByText("Esta gravação não tem transcrição.")).toBeVisible();
  await expect(page.getByRole("button", { name: /^Ouvir trecho|^Descartar/ })).toHaveCount(0);
}

async function expectRecorded(page: Page): Promise<void> {
  await expect(page.getByRole("heading", { name: "Gravada", exact: true })).toBeVisible(settle);
}

async function expectPlayable(page: Page, browserName: string): Promise<void> {
  await page.getByRole("button", { name: "Ouvir trecho 1" }).click();
  const player = page.locator("audio").first();
  await expect(player).toBeVisible();
  if (browserName === "chromium") {
    await expect.poll(() => player.evaluate((audio: HTMLAudioElement) => (Number.isFinite(audio.duration) ? audio.duration : 0)), settle).toBeGreaterThan(0);
  }
}

test.describe("audio kept on the phone until it is sent", () => {
  test.describe.configure({ mode: "parallel" });
  test.use({ serviceWorkers: "block" });

  test.beforeEach(async ({ page }) => {
    await installFakeMicrophone(page);
    await installFakeWakeLock(page);
  });

  test("keeps recording without a connection, sends everything when it returns, and the audio plays (CA-05, CA-06)", async ({ page, context, browserName }) => {
    await openNewMeeting(page);
    await startRecording(page);

    const reconnect = await blockChunkUploads(context);
    await expect(page.getByText(/Sem conexão\. O áudio está guardado neste aparelho/)).toBeVisible({ timeout: 20_000 });
    await expect(page.getByText(/^Enviando 0 de [1-9]\d*$/)).toBeVisible();
    await expect(controls(page).getByRole("heading", { name: "Gravando" })).toBeVisible();

    const meetingRoute = /\/api\/organizations\/[^/]+\/meetings\/[^/]+$/;
    let refused = 0;
    await context.route(meetingRoute, (route) => {
      refused += 1;
      return route.abort("connectionfailed");
    });
    await page.evaluate(() => document.dispatchEvent(new Event("visibilitychange", { bubbles: true })));
    await expect.poll(() => refused, { timeout: 10_000 }).toBeGreaterThanOrEqual(2);
    await page.waitForTimeout(500);
    await expect(controls(page).getByRole("heading", { name: "Gravando" })).toBeVisible();
    await context.unroute(meetingRoute);

    await reconnect();
    await page.evaluate(() => window.dispatchEvent(new Event("online")));
    await expect(page.getByText(progress)).toHaveCount(0, settle);
    await expect(page.getByText(/Sem conexão\. O áudio está guardado/)).toHaveCount(0);

    await endRecording(page);
    await expect(page.getByText("Gravação encerrada. Todo o áudio foi enviado.")).toBeVisible(settle);
    await expectRecorded(page);
    await expect.poll(() => localAudio(page)).toEqual({ recordings: 0, chunks: 0 });
    await page.reload();
    await expectRecorded(page);
    await expectPlayable(page, browserName);
  });

  test("shows an interrupted capture with a large alert, resumes it as a new segment, shows the gap on the meeting and in the Transcript, and discards both", async ({ page, browserName }) => {
    await openNewMeeting(page);
    await startRecording(page);
    await recordFor(page, 6);

    await interruptMicrophone(page);

    const alert = page.getByRole("alert").filter({ hasText: "Gravação interrompida" });
    await expect(alert).toBeVisible();
    await expect(alert).toContainText("Toque em Retomar");
    await expect.poll(() => liveTracks(page)).toBe(0);
    await page.waitForTimeout(4000);

    await page.getByRole("button", { name: "Retomar" }).click();
    await expect(controls(page).getByRole("heading", { name: "Gravando" })).toBeVisible();
    await expect(alert).toHaveCount(0);
    await expect.poll(() => liveTracks(page)).toBe(1);
    await page.waitForTimeout(6000);
    await endRecording(page);

    await expect(page.getByText("Gravação encerrada. Todo o áudio foi enviado.")).toBeVisible(settle);
    await expectRecorded(page);
    await expect(page.getByText("Trechos sem áudio, contados a partir do início da gravação:")).toBeVisible();
    await expect(page.getByText("Nenhuma lacuna")).toHaveCount(0);
    await page.reload();
    await expect(page.getByRole("button", { name: "Ouvir trecho 2" })).toBeVisible();
    await expectPlayable(page, browserName);
    await expectTurnPlays(page, browserName);
    await discardEverything(page);
  });

  test("ends at once with progress, keeps sending after a reload, and reaches Recorded", async ({ page, context }) => {
    await openNewMeeting(page);
    const unblock = await blockChunkUploads(context);
    await startRecording(page);
    await recordFor(page, 6);

    await endRecording(page);
    await expect(page.getByText(/^Enviando 0 de [1-9]\d*$/)).toBeVisible();
    await expect(page.getByRole("heading", { name: "Enviando áudio" })).toBeVisible(settle);

    await page.reload();
    await expect(page.getByText(/^Enviando 0 de [1-9]\d*$/)).toBeVisible();
    await expect.poll(async () => (await localAudio(page)).chunks).toBeGreaterThan(0);

    await unblock();
    await expectRecorded(page);
    await expect.poll(() => localAudio(page)).toEqual({ recordings: 0, chunks: 0 });
  });

  test("offers to resume a recording that was running when the page was reloaded", async ({ page }) => {
    await openNewMeeting(page);
    await startRecording(page);
    await recordFor(page, 6);

    await page.reload();

    await expect(page.getByRole("alert").filter({ hasText: "Gravação interrompida" })).toBeVisible();
    await expect.poll(() => liveTracks(page)).toBe(0);
    await page.waitForTimeout(3000);
    await page.getByRole("button", { name: "Retomar" }).click();
    await expect(controls(page).getByRole("heading", { name: "Gravando" })).toBeVisible();
    await page.waitForTimeout(6000);
    await endRecording(page);
    await expect(page.getByText("Gravação encerrada. Todo o áudio foi enviado.")).toBeVisible(settle);
    await expectRecorded(page);
    await expect(page.getByText("Trechos sem áudio, contados a partir do início da gravação:")).toBeVisible();
  });

  test.describe("signing out", () => {
    async function leaveWithWaitingAudio(page: Page, context: Parameters<typeof blockChunkUploads>[0]) {
      await openNewMeeting(page);
      const unblock = await blockChunkUploads(context);
      await startRecording(page);
      await recordFor(page, 6);
      await page.getByRole("button", { name: "Voltar" }).click();
      await expect(page.getByRole("button", { name: "Nova reunião" })).toBeVisible();
      await expect.poll(async () => (await localAudio(page)).chunks).toBeGreaterThan(0);
      return unblock;
    }

    test("warns when audio is waiting, and signs out once it was sent", async ({ page, context }) => {
      const unblock = await leaveWithWaitingAudio(page, context);

      await page.getByRole("button", { name: "Sair", exact: true }).click();
      const warning = page.getByRole("alertdialog");
      await expect(warning).toContainText("Há áudio esperando para ser enviado");
      await warning.getByRole("button", { name: "Cancelar" }).click();
      await expect(page.getByRole("alertdialog")).toHaveCount(0);

      await page.getByRole("button", { name: "Sair", exact: true }).click();
      await page.getByRole("alertdialog").getByRole("button", { name: "Enviar antes de sair" }).click();
      await expect(page.getByText(/Enviando o áudio antes de sair/)).toBeVisible();
      await expect(page).not.toHaveURL(/\/login/);

      await unblock();
      await expect(page).toHaveURL(/\/login/, settle);
      await expect.poll(() => localAudio(page)).toEqual({ recordings: 0, chunks: 0 });
    });

    test("deletes the waiting audio and the device secret when the User leaves without sending", async ({ page, context }) => {
      await leaveWithWaitingAudio(page, context);

      await page.getByRole("button", { name: "Sair", exact: true }).click();
      await page.getByRole("alertdialog").getByRole("button", { name: "Sair e apagar o áudio" }).click();

      await expect(page).toHaveURL(/\/login/, settle);
      expect(await localAudio(page)).toEqual({ recordings: 0, chunks: 0 });
    });
  });
});
