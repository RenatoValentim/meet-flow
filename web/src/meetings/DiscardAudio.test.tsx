import { onlineManager } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { errorReply, FakeNetwork, providersFor, type Reply } from "../testing/fakeApi.tsx";
import type { TranscriptStatus } from "../transcripts/transcriptApi.ts";
import { DiscardAudio } from "./DiscardAudio.tsx";
import type { Meeting } from "./meetingsApi.ts";

const transcriptRoute = "GET /organizations/org-1/meetings/m-1/transcript";
const discardRoute = "POST /organizations/org-1/meetings/m-1/discard-audio";

const discarded: Meeting = {
  id: "m-1",
  department_id: "d-1",
  title: "Semanal",
  agenda: "",
  scheduled_at: null,
  time_zone: "America/Sao_Paulo",
  status: "recorded",
  confidential: false,
  audio_state: "discarded",
  audio_expires_at: null,
};
const erased: Reply = { status: 200, body: discarded };

const transcript = (status: TranscriptStatus): Reply => ({
  status: 200,
  body: { status, voices_need_checking: false, can_retry: false, can_correct: true, revision: 0, needs_new_review: false, voices: [], entries: [] },
});

function show(transcripts: [Reply, ...Reply[]], discards: Reply[] = [erased], mayDiscard = true) {
  const network = new FakeNetwork().reply(transcriptRoute, ...transcripts).reply(discardRoute, ...discards);
  const { Providers } = providersFor(network);
  render(<DiscardAudio organizationId="org-1" meeting={mayDiscard ? { id: "m-1", can_discard_audio: true } : { id: "m-1" }} />, { wrapper: Providers });
  return network;
}

const open = () => fireEvent.click(screen.getByText("Descartar áudio…"));
const submit = () => fireEvent.submit(screen.getByRole("form", { name: "Descartar o áudio" }));
const radio = (label: RegExp) => screen.getByRole<HTMLInputElement>("radio", { name: label });
const choose = (label: RegExp) => fireEvent.click(radio(label));
const isDisabled = (label: string) => screen.getByText<HTMLIonButtonElement>(label).disabled;

describe("discarding the audio", () => {
  afterEach(() => onlineManager.setOnline(true));

  it("is not offered to who may not do it", () => {
    show([transcript("ready")], [erased], false);
    expect(screen.queryByText("Descartar áudio…")).toBeNull();
  });

  it("asks what to erase with nothing chosen, says what each choice does and that it cannot be undone", async () => {
    show([transcript("ready")]);
    open();
    expect(await screen.findByText("O texto fica: dá para ler, buscar e corrigir.")).toBeTruthy();
    expect(screen.getByText("Apaga também as correções, os nomes das vozes e a revisão.")).toBeTruthy();
    expect(screen.getByText(/Isto não pode ser desfeito/)).toBeTruthy();
    expect(screen.getAllByRole<HTMLInputElement>("radio").map((option) => option.checked)).toEqual([false, false]);
    expect(isDisabled("Escolha o que apagar")).toBe(true);
  });

  it.each([
    { choice: "keep", label: /^Só o áudio/, confirm: "Apagar o áudio", done: "O áudio foi apagado. O texto continua aqui." },
    { choice: "erase", label: /^O áudio e o texto/, confirm: "Apagar o áudio e o texto", done: "O áudio e o texto foram apagados." },
  ])("sends the choice $choice, names it on the button, and says what was erased", async ({ choice, label, confirm, done }) => {
    const network = show([transcript("ready")]);
    open();
    await screen.findByText("Escolha o que apagar:");
    choose(label);
    await waitFor(() => expect(isDisabled(confirm)).toBe(false));
    submit();
    expect(await screen.findByText(done)).toBeTruthy();
    expect(network.callsTo(discardRoute).map((call) => call.body)).toEqual([{ transcript: choice }]);
  });

  it.each([
    { status: "in_progress" as const, told: /interrompe a transcrição/ },
    { status: "failed" as const, told: /Esta reunião não tem texto/ },
    { status: "unavailable" as const, told: /Esta reunião não tem texto/ },
  ])("asks for no choice while the Transcript is $status", async ({ status, told }) => {
    const network = show([transcript(status)]);
    open();
    expect(await screen.findByText(told)).toBeTruthy();
    expect(screen.queryByRole("radio")).toBeNull();
    submit();
    expect(await screen.findByText("O áudio foi apagado.")).toBeTruthy();
    expect(network.callsTo(discardRoute).map((call) => call.body)).toEqual([{}]);
  });

  it("asks for the choice when the text became ready meanwhile", async () => {
    show([transcript("in_progress"), transcript("ready")], [errorReply(409, "transcript_choice_required")]);
    open();
    await screen.findByText(/interrompe a transcrição/);
    submit();
    expect((await screen.findByRole("alert")).textContent).toContain("Nada foi apagado");
    expect(screen.getByText("Escolha o que apagar:")).toBeTruthy();
    expect(isDisabled("Escolha o que apagar")).toBe(true);
  });

  it("changes nothing when the person gives up, and forgets the choice", async () => {
    const network = show([transcript("ready")]);
    open();
    await screen.findByText("Escolha o que apagar:");
    choose(/^O áudio e o texto/);
    await screen.findByText("Apagar o áudio e o texto");
    fireEvent.click(screen.getByText("Cancelar"));
    open();
    expect(await screen.findByText("Escolha o que apagar")).toBeTruthy();
    expect(network.callsTo(discardRoute)).toHaveLength(0);
  });

  it("offers to try again when it cannot tell whether there is a text", async () => {
    show([errorReply(403, "edit_denied"), transcript("ready")]);
    open();
    await screen.findByRole("alert");
    fireEvent.click(screen.getByText("Tentar de novo"));
    expect(await screen.findByText("Escolha o que apagar:")).toBeTruthy();
  });
});
