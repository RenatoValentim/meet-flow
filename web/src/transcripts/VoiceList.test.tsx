import { onlineManager } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { errorReply, FakeNetwork, providersFor, type Reply } from "../testing/fakeApi.tsx";
import type { IdentifiedVoice, Transcript, TranscriptEntry } from "./transcriptApi.ts";
import { TranscriptSection } from "./TranscriptSection.tsx";

const base = "/organizations/org-1/meetings/m-1";
const nameRoute = `PUT ${base}/transcript/voices/A/name`;
const unnameRoute = `DELETE ${base}/transcript/voices/A/name`;
const participantsRoute = `GET ${base}/participants`;

const turn = (position: number, voice: string, text: string): TranscriptEntry => ({
  kind: "turn",
  start_ms: position * 1000,
  end_ms: position * 1000 + 900,
  turn: { number: position, version: 0, voice, text, overlapping: false, unintelligible: text === "", segment: 1, segment_offset_ms: position * 1000 },
});
const entries = [turn(0, "A", "Bom dia."), turn(5, "B", ""), turn(9, "B", "Tudo certo."), turn(12, "A", "Vamos.")];

const transcript = (a: string | null, changes: Partial<Transcript> = {}): Reply => {
  const voices: IdentifiedVoice[] = [a === null ? { voice: "A" } : { voice: "A", name: a }, { voice: "B" }];
  return { status: 200, body: { status: "ready", voices_need_checking: false, can_retry: false, can_correct: true, revision: 0, needs_new_review: false, voices, entries, ...changes } };
};
const participants = (...names: string[]): Reply => ({
  status: 200,
  body: { participants: names.map((name, index) => ({ id: `p-${index}`, internal: false, name })) },
});

async function show(first: Reply, invited: Reply = participants()) {
  const network = new FakeNetwork().reply(`GET ${base}/transcript`, first).reply(participantsRoute, invited);
  const { Providers } = providersFor(network);
  render(<TranscriptSection organizationId="org-1" meeting={{ id: "m-1", audio_state: "expired", time_zone: "America/Sao_Paulo" }} />, { wrapper: Providers });
  await screen.findByText("Vamos.");
  return network;
}

const voice = (name: string) => screen.getByRole("button", { name: new RegExp(`^${name}`) });
const speakers = () => [...document.querySelectorAll(".turn strong")].map((label) => label.textContent);

describe("saying who a voice is", () => {
  it("lists each voice with its first words, to tell who it is", async () => {
    await show(transcript(null));
    expect(voice("Voz A").textContent).toBe("Voz A Não identificada0:00 Bom dia.");
    expect(voice("Voz B").textContent).toBe("Voz B Não identificada0:09 Tudo certo.");
  });

  it("names every turn of the voice with one touch on a participant", async () => {
    const network = await show(transcript(null), participants("Ana Souza", "Bruno", "Bruno"));
    network.reply(nameRoute, transcript("Ana Souza"));
    fireEvent.click(voice("Voz A"));
    expect(screen.getByRole("form", { name: "Quem é a Voz A?" })).toBeTruthy();
    fireEvent.click(await screen.findByText("Ana Souza"));
    await waitFor(() => expect(speakers()).toEqual(["Ana Souza", "Voz B", "Voz B", "Ana Souza"]));
    expect(network.callsTo(nameRoute)[0]?.body).toEqual({ name: "Ana Souza" });
    expect(screen.queryByRole("form")).toBeNull();
    expect(voice("Voz A").textContent).toContain("Ana Souza");
  });

  it("accepts a typed name, and none that is blank", async () => {
    const network = await show(transcript(null));
    network.reply(nameRoute, transcript("Carla"));
    fireEvent.click(voice("Voz A"));
    const field = screen.getByLabelText<HTMLInputElement>("Nome (até 200 caracteres)");
    fireEvent.change(field, { target: { value: "   " } });
    expect(screen.getByText<HTMLIonButtonElement>("Salvar nome").disabled).toBe(true);
    expect(field.maxLength).toBe(200);
    fireEvent.change(field, { target: { value: "Carla" } });
    fireEvent.submit(screen.getByRole("form"));
    await waitFor(() => expect(speakers()[0]).toBe("Carla"));
    expect(network.callsTo(nameRoute)[0]?.body).toEqual({ name: "Carla" });
  });

  it("takes a name back", async () => {
    const network = await show(transcript("Ana"));
    network.reply(unnameRoute, transcript(null));
    expect(speakers()[0]).toBe("Ana");
    fireEvent.click(voice("Voz A"));
    fireEvent.click(screen.getByText("Deixar sem nome"));
    await waitFor(() => expect(speakers()[0]).toBe("Voz A"));
    expect(network.callsTo(unnameRoute)).toHaveLength(1);
  });

  it("offers no name to take back from a voice without one, and closes without saving", async () => {
    const network = await show(transcript(null));
    fireEvent.click(voice("Voz A"));
    expect(screen.queryByText("Deixar sem nome")).toBeNull();
    fireEvent.click(within(screen.getByRole("form")).getByText("Cancelar"));
    expect(screen.queryByRole("form")).toBeNull();
    expect(network.callsTo(nameRoute)).toHaveLength(0);
  });

  it("keeps what was typed and says what went wrong", async () => {
    const network = await show(transcript(null), errorReply(403, "edit_denied"));
    network.reply(nameRoute, errorReply(404, "voice_not_found"));
    fireEvent.click(voice("Voz A"));
    expect(await screen.findByText(/Não foi possível carregar os participantes/)).toBeTruthy();
    const field = screen.getByLabelText<HTMLInputElement>("Nome (até 200 caracteres)");
    fireEvent.change(field, { target: { value: "Carla" } });
    onlineManager.setOnline(false);
    fireEvent.submit(screen.getByRole("form"));
    expect((await screen.findByRole("alert")).textContent).toContain("Esta voz não existe mais");
    onlineManager.setOnline(true);
    expect(field.value).toBe("Carla");
  });

  it("shows the names, and no way to change them, to who may only read", async () => {
    const network = await show(transcript("Ana", { can_correct: false }));
    expect(speakers()).toEqual(["Ana", "Voz B", "Voz B", "Ana"]);
    expect(screen.queryByText("Quem falou")).toBeNull();
    expect(network.callsTo(participantsRoute)).toHaveLength(0);
  });
});
