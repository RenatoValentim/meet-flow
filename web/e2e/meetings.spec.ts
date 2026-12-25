import { allocate, expect, expectSeen, test, signIn, state, textField } from "./support.ts";

const organizer = state.accounts.find((account) => account.email === state.meetings.organizerEmail);
const betaAdmin = state.accounts.find((account) => account.email === "admin-beta@seed.example");
const notFound = "Reunião não encontrada. Ela pode não existir ou você pode não ter acesso a ela.";

function account(found: typeof organizer) {
  if (found === undefined) {
    throw new Error("seeded account missing");
  }
  return found;
}

test.describe("meetings", () => {
  test.describe.configure({ mode: "parallel" });

  test("lists the meetings of the Organization with their state", async ({ page }) => {
    await signIn(page, account(organizer));

    await expect(page.getByRole("button", { name: new RegExp(`${state.meetings.scheduledTitle}.*Agendada`) })).toBeVisible();
    await expect(page.getByRole("button", { name: new RegExp(`${state.meetings.recordedTitle}.*Gravada`) })).toBeVisible();
  });

  test("tells an Organization without meetings what to do", async ({ page }) => {
    await signIn(page, account(betaAdmin));

    await expect(page.getByText("Nenhuma reunião por aqui ainda.")).toBeVisible();
    await expect(page.getByText("Crie a primeira reunião para começar.")).toBeVisible();
  });

  test("creates a meeting from a title, saying what is needed before and after a mistake", async ({ page }) => {
    await signIn(page, allocate("member"));
    await page.getByRole("button", { name: "Nova reunião" }).click();
    await expect(page.getByText("Dê um título de 1 a 200 caracteres.")).toBeVisible();

    await page.getByRole("button", { name: "Criar reunião" }).click();
    await expect(page.getByRole("alert")).toHaveText("Informe o título da reunião.");

    const title = `Alinhamento ${Date.now()}`;
    await textField(page, "Título").fill(title);
    await page.getByRole("button", { name: "Criar reunião" }).click();

    await expect(page).toHaveURL(/\/meetings\/(?!new)[^/]+$/);
    await expect(page.getByRole("heading", { name: "Agendada" })).toBeVisible();
    await expect(page.getByRole("heading", { name: "Sem data marcada" })).toBeVisible();
    await expect(page.getByText("O áudio aparece aqui quando a gravação terminar.")).toBeVisible();
  });

  test("explains that creating needs a Department role", async ({ page }) => {
    await signIn(page, account(betaAdmin));
    await page.getByRole("button", { name: "Nova reunião" }).click();

    await expect(page.getByRole("alert")).toContainText("Você não participa de nenhum departamento");
  });

  test("shows a recorded meeting with its duration, gap, and audio, and plays each segment", async ({ page }) => {
    await signIn(page, account(organizer));
    await page.getByRole("button", { name: state.meetings.recordedTitle }).click();

    await expectSeen(page.getByRole("heading", { name: "Gravada", exact: true }));
    await expect(page.getByRole("heading", { name: "0:01" })).toBeVisible();
    await expect(page.locator("ion-item").getByText("0:01 a 0:03")).toBeVisible();
    await expect(page.getByRole("heading", { name: "Disponível", exact: true })).toBeVisible();
    await expect(page.getByText(/Disponível até/)).toBeVisible();

    await expect(page.getByRole("button", { name: "Ouvir trecho 2" })).toBeVisible();
    await page.getByRole("button", { name: "Ouvir trecho 1" }).click();
    await expect(page.locator("audio[src^='blob:']")).toHaveCount(1);

    await page.getByRole("searchbox", { name: "Buscar na transcrição" }).fill("transcricao SIMULADA");
    await expect(page.getByText(/Resultado 1 de \d+/)).toBeVisible();
    await expect(page.locator("mark[aria-current]")).toHaveText("Transcrição simulada");
    await expect(page.locator("mark[aria-current]")).toBeInViewport();
    await expect(page.getByRole("button", { name: "Voltar" })).toBeInViewport();
  });

  test("answers the same for a meeting the User cannot read as for one that does not exist", async ({ page }) => {
    await signIn(page, account(betaAdmin));

    await page.goto(`/meetings/${state.meetings.recordedId}`);
    await expect(page.getByRole("alert")).toHaveText(notFound);

    await page.goto("/meetings/does-not-exist");
    await expect(page.getByRole("alert")).toHaveText(notFound);
  });

  test("says so and offers a retry when the list cannot be loaded", async ({ page }) => {
    await page.route("**/api/organizations/*/meetings", (route) => route.abort());
    await signIn(page, allocate("member"));

    await expect(page.getByRole("alert")).toHaveText("Sem conexão com o servidor. Verifique sua internet e tente de novo.", {
      timeout: 15_000,
    });
    await expect(page.getByRole("button", { name: "Tentar de novo" })).toBeVisible();
  });

  test("explains an audio that was deleted", async ({ page }) => {
    await signIn(page, account(organizer));
    await page.getByRole("button", { name: state.meetings.recordedTitle }).click();
    await expect(page.getByRole("button", { name: "Ouvir trecho 1" })).toBeVisible();
    await page.route("**/audio/segments/1", (route) =>
      route.fulfill({ status: 410, contentType: "application/json", body: JSON.stringify({ error: { code: "audio_expired" } }) }),
    );

    await page.getByRole("button", { name: "Ouvir trecho 1" }).click();

    await expect(page.getByRole("alert")).toContainText("O áudio desta reunião foi apagado");
  });

  test("who may edit a meeting says who a voice is and corrects, splits, and joins turns, and marks the text as reviewed", async ({ page }) => {
    await signIn(page, account(organizer));
    await page.getByRole("button", { name: state.meetings.recordedTitle }).click();
    const name = `Ana ${Date.now()}`;
    await page.getByRole("region", { name: "Quem falou" }).getByRole("button", { name: /^Voz B/ }).click();
    const whoIs = page.getByRole("form", { name: "Quem é a Voz B?" });
    await whoIs.getByLabel(/nome \(até 200 caracteres\)/i).fill(name);
    await whoIs.getByRole("button", { name: "Salvar nome" }).click();
    await page.getByRole("button", { name: `Corrigir ${name}` }).click();
    const correction = page.getByRole("group", { name: `Corrigir ${name}` });
    await correction.getByLabel("Texto correto").fill(`Dito por ${name}`);
    await correction.getByRole("button", { name: "Salvar texto" }).click();
    await expect(correction).toBeHidden();
    await expect(page.getByText(`Dito por ${name}`)).toHaveCount(2);

    await page.getByRole("button", { name: `Corrigir ${name}` }).click();
    await correction.getByRole("button", { name: "Dividir", exact: true }).click();
    await correction.getByRole("button", { name: "por", exact: true }).click();
    await correction.getByRole("button", { name: "Dividir aqui" }).click();
    await expect(page.getByRole("button", { name: `Corrigir ${name}` })).toHaveCount(2);
    await page.getByRole("button", { name: `Corrigir ${name}` }).first().click();
    await correction.getByRole("button", { name: "Juntar", exact: true }).click();
    await correction.getByRole("button", { name: "Juntar falas" }).click();
    await expect(page.getByRole("button", { name: `Corrigir ${name}` })).toHaveCount(1);

    await page.reload();
    const turn = page.getByRole("listitem").filter({ hasText: "Fala corrigida" }).filter({ hasText: `Dito por ${name}` });
    await expect(turn.getByText(name, { exact: true })).toBeVisible();

    await page.getByRole("button", { name: "Marcar como revisada" }).click();
    await expect(page.getByText(/^Transcrição revisada por .+ em /)).toBeVisible();
    await page.getByRole("button", { name: `Corrigir ${name}` }).click();
    await correction.getByLabel("Texto correto").fill(`Revisto por ${name}`);
    await correction.getByRole("button", { name: "Salvar texto" }).click();
    await expect(page.getByText(/É preciso revisar de novo/)).toBeVisible();
    await expect(page.getByRole("button", { name: "Marcar como revisada" })).toBeVisible();
  });
});
