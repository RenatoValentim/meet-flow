import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { errorReply, FakeNetwork, providersFor, type Reply } from "../testing/fakeApi.tsx";
import type { Transcript } from "./transcriptApi.ts";
import { TranscriptSection } from "./TranscriptSection.tsx";

const base = "/organizations/org-1/meetings/m-1/transcript";
const readRoute = `GET ${base}`;
const correctRoute = `PUT ${base}/turns/2/text`;

const transcript = (second: string, version: number, changes: Partial<Transcript> = {}): Reply => ({
  status: 200,
  body: {
    status: "ready",
    voices_need_checking: false,
    can_retry: false,
    can_correct: true,
    revision: 0,
    needs_new_review: false,
    voices: [{ voice: "A", name: "Ana" }],
    entries: [
      { kind: "turn", start_ms: 0, end_ms: 900, turn: { number: 1, version: 0, voice: "A", text: "Bom dia.", overlapping: false, unintelligible: false, segment: 1, segment_offset_ms: 0 } },
      { kind: "turn", start_ms: 5000, end_ms: 5900, turn: { number: 2, version, voice: "A", text: second, overlapping: false, unintelligible: false, segment: 1, segment_offset_ms: 5000 } },
    ],
    ...changes,
  } satisfies Transcript,
});

async function show(reads: Reply | Reply[], audio: "available" | "expired" = "available") {
  const network = new FakeNetwork().reply(readRoute, ...[reads].flat());
  const { Providers } = providersFor(network);
  render(<TranscriptSection organizationId="org-1" meeting={{ id: "m-1", audio_state: audio, time_zone: "America/Sao_Paulo" }} />, { wrapper: Providers });
  await screen.findByText("Bom dia.");
  return network;
}

const open = () => fireEvent.click(screen.getByRole("button", { name: "Corrigir Ana, 0:05" }));
const field = () => screen.getByLabelText<HTMLTextAreaElement>("Texto correto");
const type = (value: string) => fireEvent.change(field(), { target: { value } });
const save = () => {
  const form = field().closest("form");
  if (form !== null) {
    fireEvent.submit(form);
  }
};
const saveButton = () => screen.getByText<HTMLIonButtonElement>("Salvar texto");
const texts = () => [...document.querySelectorAll(".turn-text")].map((turn) => turn.textContent);

describe("correcting the text of a turn", () => {
  it("starts from the current text and shows the corrected one, marked as corrected", async () => {
    const network = await show(transcript("Vamos comesar.", 0));
    network.reply(correctRoute, transcript("Vamos começar.", 1));
    expect(screen.queryByText("Fala corrigida")).toBeNull();
    open();
    expect(field().value).toBe("Vamos comesar.");
    expect(screen.getByText("Para ouvir de novo, toque na fala acima.")).toBeTruthy();
    type("Vamos começar.");
    save();
    await waitFor(() => expect(screen.queryByLabelText("Texto correto")).toBeNull());
    expect(texts()).toEqual(["Bom dia.", "Vamos começar."]);
    expect(screen.getAllByText("Fala corrigida")).toHaveLength(1);
    expect(network.callsTo(correctRoute)[0]?.body).toEqual({ text: "Vamos começar.", version: 0 });
  });

  it("keeps what was typed and shows the current text when somebody corrected the turn first", async () => {
    const network = await show([transcript("Vamos comesar.", 0), transcript("Vamos começar.", 1)]);
    network.reply(correctRoute, errorReply(409, "turn_changed"), transcript("Vamos começar já.", 2));
    open();
    type("Vamos começar já.");
    save();
    expect((await screen.findByRole("alert")).textContent).toContain("Outra pessoa mudou esta fala");
    expect(texts()[1]).toBe("Vamos começar.");
    expect(field().value).toBe("Vamos começar já.");

    save();
    await waitFor(() => expect(screen.queryByLabelText("Texto correto")).toBeNull());
    expect(network.callsTo(correctRoute).map((call) => call.body)).toEqual([
      { text: "Vamos começar já.", version: 0 },
      { text: "Vamos começar já.", version: 1 },
    ]);
  });

  it("tells the limit from the start and by how much a text is over it", async () => {
    await show(transcript("Olá", 0));
    open();
    expect(screen.getByText("3 de 10.000 caracteres")).toBeTruthy();
    type("😀".repeat(10_000));
    expect(saveButton().disabled).toBe(false);
    type("a".repeat(10_002));
    expect(screen.getByRole("alert").textContent).toMatch(/: 2\.$/);
    expect(saveButton().disabled).toBe(true);
    type("  ");
    expect(saveButton().disabled).toBe(true);
  });

  it("keeps what was typed after another failure, and drops it on closing", async () => {
    const network = await show(transcript("Olá", 0));
    network.reply(correctRoute, errorReply(403, "edit_denied"));
    open();
    type("Oi");
    save();
    expect((await screen.findByRole("alert")).textContent).not.toBe("");
    expect(field().value).toBe("Oi");
    expect(network.callsTo(readRoute)).toHaveLength(1);
    fireEvent.click(screen.getByText("Fechar"));
    open();
    expect(field().value).toBe("Olá");
  });

  it("works once the audio is gone, without offering to listen", async () => {
    await show(transcript("Olá", 0), "expired");
    open();
    expect(screen.queryByText("Para ouvir de novo, toque na fala acima.")).toBeNull();
  });

  it("offers no correction to who may only read, and still says what was corrected", async () => {
    await show(transcript("Olá", 1, { can_correct: false }));
    expect(screen.queryByText("Corrigir")).toBeNull();
    expect(screen.getAllByText("Fala corrigida")).toHaveLength(1);
  });
});
