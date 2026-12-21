import { expect, allocate, signIn } from "./support.ts";
import type { BrowserContext, Page } from "@playwright/test";

export const noticeText = "Esta reunião será gravada. Quem participa concorda com a gravação.";

export async function openNewMeeting(page: Page): Promise<string> {
  await signIn(page, allocate("member"));
  await page.getByRole("button", { name: "Nova reunião" }).click();
  await page.getByRole("textbox", { name: "Título" }).fill(`Gravação ${Date.now()}`);
  await page.getByRole("button", { name: "Criar reunião" }).click();
  await expect(page).toHaveURL(/\/meetings\/(?!new)[^/]+$/);
  return new URL(page.url()).pathname;
}

export const controls = (page: Page) => page.getByRole("region", { name: "Gravação" });

export async function confirmNotice(page: Page): Promise<void> {
  const confirmation = page.getByRole("checkbox", { name: /Li o aviso/ });
  await confirmation.click();
  await expect(confirmation).toBeChecked();
}

export async function prepare(page: Page): Promise<void> {
  await confirmNotice(page);
  await page.getByRole("button", { name: "Testar microfone" }).click();
  await expect(page.getByText("Microfone pronto.")).toBeVisible();
}

export async function startRecording(page: Page): Promise<void> {
  await prepare(page);
  await page.getByRole("button", { name: "Iniciar gravação" }).click();
  await expect(controls(page).getByRole("heading", { name: "Gravando" })).toBeVisible();
}


const chunkRoutes = "**/api/organizations/*/meetings/*/audio/segments/*/chunks/*";

/** Makes every chunk upload fail as if the network dropped, until the returned function is called. */
export async function blockChunkUploads(context: BrowserContext): Promise<() => Promise<void>> {
  await context.route(chunkRoutes, (route) => route.abort("connectionfailed"));
  return () => context.unroute(chunkRoutes);
}

/** How many recordings and chunks this browser still holds in IndexedDB. */
export function localAudio(page: Page): Promise<{ recordings: number; chunks: number }> {
  return page.evaluate(
    () =>
      new Promise<{ recordings: number; chunks: number }>((resolve, reject) => {
        const opening = indexedDB.open("meet-flow");
        opening.onerror = () => reject(new Error("cannot open the local store"));
        opening.onsuccess = () => {
          const database = opening.result;
          const transaction = database.transaction(["recordings", "chunks"], "readonly");
          const recordings = transaction.objectStore("recordings").count();
          const chunks = transaction.objectStore("chunks").count();
          transaction.oncomplete = () => {
            database.close();
            resolve({ recordings: recordings.result, chunks: chunks.result });
          };
        };
      }),
  );
}
