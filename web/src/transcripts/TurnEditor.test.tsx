import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { errorReply, FakeNetwork, providersFor, type Reply } from "../testing/fakeApi.tsx";
import type { Transcript, TranscriptEntry } from "./transcriptApi.ts";
import { TranscriptSection } from "./TranscriptSection.tsx";

const base = "/organizations/org-1/meetings/m-1/transcript";
const readRoute = `GET ${base}`;

const turn = (number: number, voice: string, text: string, segment = 1, version = 0): TranscriptEntry => ({
  kind: "turn",
  start_ms: number * 1000,
  end_ms: number * 1000 + 900,
  turn: { number, version, voice, text, overlapping: false, unintelligible: false, segment, segment_offset_ms: number * 1000 },
});
const transcript = (...entries: TranscriptEntry[]): Reply => ({
  status: 200,
  body: {
    status: "ready",
    voices_need_checking: false,
    can_retry: false,
    can_correct: true,
    revision: 0,
    needs_new_review: false,
    voices: [{ voice: "A", name: "Ana" }, { voice: "B" }],
    entries,
  } satisfies Transcript,
});
const mixedUp = transcript(turn(1, "A", "Tudo 😀 bem? Tudo."), turn(2, "B", "E você?"), turn(3, "A", "Voltei.", 2));

async function correcting(number: number, panel: string, ...reads: Reply[]) {
  const network = new FakeNetwork().reply(readRoute, ...(reads.length === 0 ? [mixedUp] : reads));
  const { Providers } = providersFor(network);
  render(<TranscriptSection organizationId="org-1" meeting={{ id: "m-1", audio_state: "expired", time_zone: "America/Sao_Paulo" }} />, { wrapper: Providers });
  fireEvent.click(await screen.findByRole("button", { name: new RegExp(`^Corrigir .*, 0:0${number}$`) }));
  const editor = within(screen.getByRole("group"));
  fireEvent.click(editor.getByRole("button", { name: panel }));
  return { network, editor };
}

const spoken = () => [...document.querySelectorAll(".turn-body")].map((body) => `${body.querySelector("strong")?.textContent}: ${body.querySelector(".turn-text")?.textContent}`);

describe("correcting who said a turn", () => {
  it("gives it to another voice or to a new one, and not to the voice it has", async () => {
    const { network, editor } = await correcting(1, "Quem falou");
    network.reply(`PUT ${base}/turns/1/voice`, transcript(turn(1, "B", "Tudo", 1, 1)));
    expect(editor.queryByText("Ana (Voz A)")).toBeNull();
    expect(editor.getByText("Outra pessoa")).toBeTruthy();
    fireEvent.click(editor.getByText("Voz B"));
    await waitFor(() => expect(spoken()).toEqual(["Voz B: Tudo"]));
    expect(network.callsTo(`PUT ${base}/turns/1/voice`)[0]?.body).toEqual({ voice: "B", version: 0 });
    expect(screen.queryByRole("group")).toBeNull();
  });

  it("asks for a new voice with no name for it", async () => {
    const { network, editor } = await correcting(2, "Quem falou");
    network.reply(`PUT ${base}/turns/2/voice`, mixedUp);
    expect(editor.getByText("Ana (Voz A)")).toBeTruthy();
    fireEvent.click(editor.getByText("Outra pessoa"));
    await waitFor(() => expect(network.callsTo(`PUT ${base}/turns/2/voice`)[0]?.body).toEqual({ voice: "", version: 0 }));
  });
});

describe("splitting a turn", () => {
  it("splits before the word that was touched, counting characters as the platform does", async () => {
    const { network, editor } = await correcting(1, "Dividir");
    network.reply(`POST ${base}/turns/1/split`, transcript(turn(1, "A", "Tudo 😀 bem?", 1, 1), turn(4, "A", "Tudo.", 1, 1)));
    const splitButton = editor.getByText<HTMLIonButtonElement>("Dividir aqui");
    expect(splitButton.disabled).toBe(true);
    fireEvent.click(editor.getByRole("button", { name: "Tudo." }));
    expect(editor.getByRole("button", { name: "Tudo." }).getAttribute("aria-pressed")).toBe("true");
    fireEvent.click(splitButton);
    await waitFor(() => expect(spoken()).toEqual(["Ana: Tudo 😀 bem?", "Ana: Tudo."]));
    expect(network.callsTo(`POST ${base}/turns/1/split`)[0]?.body).toEqual({ at: 12, version: 0 });
  });

  it("asks for the place again when somebody changed the text first", async () => {
    const { network, editor } = await correcting(1, "Dividir", mixedUp, transcript(turn(1, "A", "Outro texto aqui", 1, 1)));
    network.reply(`POST ${base}/turns/1/split`, errorReply(409, "turn_changed"));
    fireEvent.click(editor.getByRole("button", { name: "Tudo." }));
    fireEvent.click(editor.getByText("Dividir aqui"));
    expect((await screen.findByRole("alert")).textContent).toContain("Outra pessoa mudou esta fala");
    expect(editor.getByRole("button", { name: "aqui" })).toBeTruthy();
    expect(editor.getByText<HTMLIonButtonElement>("Dividir aqui").disabled).toBe(true);
  });

  it("explains that a turn of one word cannot be split", async () => {
    const { editor } = await correcting(3, "Dividir");
    expect(editor.getByText(/menos de duas palavras/)).toBeTruthy();
    expect(editor.queryByText("Dividir aqui")).toBeNull();
  });
});

describe("joining turns", () => {
  it("shows the next turn and which voice the result keeps before joining", async () => {
    const { network, editor } = await correcting(1, "Juntar");
    network.reply(`POST ${base}/turns/1/join`, transcript(turn(1, "A", "Tudo 😀 bem? Tudo. E você?", 1, 1)));
    expect(editor.getByText("Entra no fim desta a fala seguinte, de Voz B:")).toBeTruthy();
    expect(editor.getByText("E você?")).toBeTruthy();
    expect(editor.getByText(/A fala juntada fica com/).textContent).toBe("A fala juntada fica com Ana.");
    fireEvent.click(editor.getByText("Juntar falas"));
    await waitFor(() => expect(spoken()).toEqual(["Ana: Tudo 😀 bem? Tudo. E você?"]));
    expect(network.callsTo(`POST ${base}/turns/1/join`)[0]?.body).toEqual({ version: 0, next: 2, next_version: 0 });
  });

  it("explains why a turn before another part of the recording, a gap, or nothing cannot be joined", async () => {
    const { editor } = await correcting(2, "Juntar");
    expect(editor.getByText(/no mesmo trecho da gravação/)).toBeTruthy();
    expect(editor.queryByText("Juntar falas")).toBeNull();
  });

  it("explains that two turns are too long together", async () => {
    const { editor } = await correcting(1, "Juntar", transcript(turn(1, "A", "a".repeat(5000)), turn(2, "A", "b".repeat(5000))));
    expect(editor.getByText(/passam de 10\.000 caracteres/)).toBeTruthy();
    expect(editor.queryByText("Juntar falas")).toBeNull();
  });
});

it("keeps the typed text while the person looks at the other corrections", async () => {
  const { editor } = await correcting(1, "Texto");
  fireEvent.change(editor.getByLabelText("Texto correto"), { target: { value: "digitado" } });
  fireEvent.click(editor.getByRole("button", { name: "Juntar" }));
  fireEvent.click(editor.getByRole("button", { name: "Texto" }));
  expect(editor.getByLabelText<HTMLTextAreaElement>("Texto correto").value).toBe("digitado");
});
