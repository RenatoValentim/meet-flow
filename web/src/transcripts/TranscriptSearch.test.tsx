import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import type { AudioState } from "../meetings/meetingsApi.ts";
import { FakeNetwork, providersFor } from "../testing/fakeApi.tsx";
import type { TranscriptEntry } from "./transcriptApi.ts";
import { TranscriptSection } from "./TranscriptSection.tsx";

const turn = (position: number, text: string): TranscriptEntry => ({
  kind: "turn",
  start_ms: position * 1000,
  end_ms: position * 1000 + 900,
  turn: { number: position, version: 0, voice: "A", text, overlapping: false, unintelligible: false, segment: 1, segment_offset_ms: position * 1000 },
});
const gap: TranscriptEntry = { kind: "gap", start_ms: 1000, end_ms: 2000 };
const entries = [turn(0, "A reunião começou."), gap, turn(2, "Boa Reuniao, <b>reuniões</b> assim ajudam."), turn(3, "Até amanhã.")];

async function show(audio: AudioState = "available") {
  const network = new FakeNetwork().reply("GET /organizations/org-1/meetings/m-1/transcript", {
    status: 200,
    body: { status: "ready", voices_need_checking: false, can_retry: false, can_correct: false, revision: 0, needs_new_review: false, voices: [], entries },
  });
  const { Providers } = providersFor(network);
  render(<TranscriptSection organizationId="org-1" meeting={{ id: "m-1", audio_state: audio, time_zone: "America/Sao_Paulo" }} />, { wrapper: Providers });
  await screen.findByText("Até amanhã.");
  return network;
}

const field = () => screen.getByLabelText("Buscar na transcrição");
const type = (value: string) => fireEvent.change(field(), { target: { value } });
const button = (place: "first" | "last"): HTMLIonButtonElement => {
  const found = document.querySelector<HTMLIonButtonElement>(`.transcript-search ion-button:${place}-of-type`);
  if (found === null) {
    throw new Error("the search has no buttons");
  }
  return found;
};
const previous = () => button("first");
const next = () => button("last");
const marked = () => [...document.querySelectorAll("mark")].map((mark) => mark.textContent);
const current = () => document.querySelector("mark[aria-current]")?.textContent;

describe("searching a Transcript", () => {
  it("marks every result, counts them, and shows the first", async () => {
    await show();
    type("reuniao");
    expect(await screen.findByText("Resultado 1 de 2")).toBeTruthy();
    expect(marked()).toEqual(["reunião", "Reuniao"]);
    expect(current()).toBe("reunião");
    expect(screen.getByText(/<b>reuniões<\/b> assim ajudam/)).toBeTruthy();
  });

  it("moves to the next and the previous result, around the ends", async () => {
    await show();
    type("reuni");
    await screen.findByText("Resultado 1 de 3");
    fireEvent.click(next());
    expect(await screen.findByText("Resultado 2 de 3")).toBeTruthy();
    expect(current()).toBe("Reuni");
    fireEvent.keyDown(field(), { key: "Enter" });
    expect(await screen.findByText("Resultado 3 de 3")).toBeTruthy();
    fireEvent.click(next());
    expect(await screen.findByText("Resultado 1 de 3")).toBeTruthy();
    fireEvent.click(previous());
    expect(await screen.findByText("Resultado 3 de 3")).toBeTruthy();
    fireEvent.keyDown(field(), { key: "Enter", shiftKey: true });
    expect(await screen.findByText("Resultado 2 de 3")).toBeTruthy();
  });

  it("starts from the first result again when the words change", async () => {
    await show();
    type("reuni");
    await screen.findByText("Resultado 1 de 3");
    fireEvent.click(next());
    type("reuniao");
    expect(await screen.findByText("Resultado 1 de 2")).toBeTruthy();
  });

  it("says there is no result, and marks nothing once the field is empty", async () => {
    await show();
    type("orçamento");
    expect(await screen.findByText(/Nenhum resultado/)).toBeTruthy();
    expect(next().disabled).toBe(true);
    fireEvent.keyDown(field(), { key: "Enter" });
    type("reuni");
    await screen.findByText("Resultado 1 de 3");
    type("");
    await vi.waitFor(() => expect(marked()).toEqual([]));
    expect(screen.queryByText(/Resultado 1/)).toBeNull();
  });

  it("works once the audio is gone, and never sends the words anywhere", async () => {
    const network = await show("expired");
    const before = network.calls.length;
    type("amanha");
    expect(await screen.findByText("Resultado 1 de 1")).toBeTruthy();
    expect(marked()).toEqual(["amanhã"]);
    expect(network.calls).toHaveLength(before);
    expect(window.location.href).not.toContain("amanha");
  });
});
