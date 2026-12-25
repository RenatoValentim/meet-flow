import { onlineManager } from "@tanstack/react-query";
import { fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { errorReply, FakeNetwork, providersFor, type Reply } from "../testing/fakeApi.tsx";
import type { Transcript, TranscriptEntry } from "./transcriptApi.ts";
import { TranscriptSection } from "./TranscriptSection.tsx";

const readRoute = "GET /organizations/org-1/meetings/m-1/transcript";
const reviewRoute = "POST /organizations/org-1/meetings/m-1/transcript/review";
const review = { by: "Bia Lima", at: "2026-12-25T15:30:00Z" };

const spoken = (text: string): TranscriptEntry => ({
  kind: "turn",
  start_ms: 0,
  end_ms: 1000,
  turn: { number: 1, version: 0, voice: "A", text, overlapping: false, unintelligible: false, segment: 1, segment_offset_ms: 0 },
});

const reply = (changes: Partial<Transcript> = {}): Reply => ({
  status: 200,
  body: {
    status: "ready",
    voices_need_checking: false,
    can_retry: false,
    can_correct: true,
    revision: 4,
    needs_new_review: false,
    voices: [{ voice: "A", name: "Ana" }, { voice: "B" }, { voice: "C" }],
    entries: [spoken("Bom dia.")],
    ...changes,
  },
});

async function show(reads: [Reply, ...Reply[]], reviews: Reply[] = []) {
  const network = new FakeNetwork().reply(readRoute, ...reads);
  if (reviews.length > 0) {
    network.reply(reviewRoute, ...reviews);
  }
  const { Providers } = providersFor(network);
  render(<TranscriptSection organizationId="org-1" meeting={{ id: "m-1", audio_state: "expired", time_zone: "America/Sao_Paulo" }} />, { wrapper: Providers });
  await screen.findByText("Bom dia.");
  return network;
}

const mark = () => fireEvent.click(screen.getByText("Marcar como revisada"));
const button = () => screen.queryByText("Marcar como revisada");

describe("reviewing a Transcript", () => {
  afterEach(() => onlineManager.setOnline(true));

  it("marks the revision on the screen, and then says who reviewed it and when", async () => {
    const network = await show([reply()], [reply({ review })]);
    expect(screen.getByText(/ainda não revisado.*no fim do texto/)).toBeTruthy();
    mark();
    expect(await screen.findByText(/Transcrição revisada por Bia Lima em 25 de dezembro de 2026.*12:30.*tira esta marca/)).toBeTruthy();
    expect(network.callsTo(reviewRoute)[0]?.body).toEqual({ revision: 4 });
    expect(screen.queryByText(/ainda não revisado/)).toBeNull();
    expect(button()).toBeNull();
  });

  it("points out the voices without a name, and only those, without holding the review back", async () => {
    await show([reply()], [reply({ review })]);
    expect(screen.getByText(/Vozes ainda sem nome: Voz B, Voz C\./)).toBeTruthy();
    mark();
    await screen.findByText(/revisada por Bia Lima/);
  });

  it("says nothing about names when every voice has one", async () => {
    await show([reply({ voices: [{ voice: "A", name: "Ana" }] })]);
    expect(button()).toBeTruthy();
    expect(screen.queryByText(/ainda sem nome/)).toBeNull();
  });

  it("asks for a new review once a change removed the mark", async () => {
    await show([reply({ needs_new_review: true })]);
    expect(screen.getByText(/O texto mudou depois da última revisão/)).toBeTruthy();
    expect(button()).toBeTruthy();
  });

  it("shows readers the state of the review, and no way to change it", async () => {
    await show([reply({ can_correct: false })]);
    expect(screen.getByText("Texto automático, ainda não revisado. Pode conter erros nas palavras e em quem falou.")).toBeTruthy();
    expect(button()).toBeNull();
    await show([reply({ can_correct: false, review: { at: review.at } })]);
    expect((await screen.findByText(/^Transcrição revisada em 25 de dezembro/)).textContent).not.toContain("tira esta marca");
  });

  it("shows what somebody else changed instead of marking it, and then marks the new text", async () => {
    const network = await show(
      [reply(), reply({ revision: 5, entries: [spoken("Boa tarde.")] })],
      [errorReply(409, "transcript_changed"), reply({ revision: 5, review })],
    );
    mark();
    expect((await screen.findByRole("alert")).textContent).toContain("Outra pessoa mudou a transcrição");
    expect(screen.getByText("Boa tarde.")).toBeTruthy();
    mark();
    await screen.findByText(/revisada por Bia Lima/);
    expect(network.callsTo(reviewRoute).map((call) => call.body)).toEqual([{ revision: 4 }, { revision: 5 }]);
  });

  it("fails at once without a connection instead of waiting for one", async () => {
    const network = await show([reply()], [reply({ review })]);
    onlineManager.setOnline(false);
    mark();
    await screen.findByText(/revisada por Bia Lima/);
    expect(network.callsTo(reviewRoute)).toHaveLength(1);
  });
});
