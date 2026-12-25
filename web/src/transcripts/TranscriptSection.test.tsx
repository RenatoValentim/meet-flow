import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { AudioFetcher } from "../meetings/audioApi.ts";
import type { AudioState } from "../meetings/meetingsApi.ts";
import { errorReply, FakeNetwork, providersFor, type Reply } from "../testing/fakeApi.tsx";
import type { Transcript, TranscriptEntry } from "./transcriptApi.ts";
import { TranscriptSection } from "./TranscriptSection.tsx";

const route = "GET /organizations/org-1/meetings/m-1/transcript";

const first: TranscriptEntry = {
  kind: "turn",
  start_ms: 0,
  end_ms: 4000,
  turn: { voice: "A", text: "Bom dia a todos.", overlapping: false, unintelligible: false, segment: 1, segment_offset_ms: 0 },
};
const second: TranscriptEntry = {
  kind: "turn",
  start_ms: 4000,
  end_ms: 9000,
  turn: { voice: "B", text: "<b>Bom dia</b>", overlapping: true, unintelligible: false, segment: 1, segment_offset_ms: 4000 },
};
const gap: TranscriptEntry = { kind: "gap", start_ms: 10_000, end_ms: 65_000 };
const afterGap: TranscriptEntry = {
  kind: "turn",
  start_ms: 67_500,
  end_ms: 70_000,
  turn: { voice: "C", text: "", overlapping: false, unintelligible: true, segment: 2, segment_offset_ms: 2500 },
};

const reply = (transcript: Partial<Transcript>): Reply => ({
  status: 200,
  body: { status: "ready", voices_need_checking: false, entries: [], ...transcript },
});

function show(replies: Reply[], options: { audio?: AudioState | null; fetcher?: AudioFetcher } = {}) {
  const network = new FakeNetwork().reply(route, ...replies);
  const { Providers } = providersFor(network);
  const { audio = "available", fetcher = () => Promise.reject(new TypeError("no audio in this test")) } = options;
  render(<TranscriptSection organizationId="org-1" meeting={{ id: "m-1", audio_state: audio }} fetcher={fetcher} pollMs={5} />, { wrapper: Providers });
  return network;
}

describe("TranscriptSection", () => {
  it("says the text is being prepared and shows it when it is ready, without a reload", async () => {
    const network = show([reply({ status: "in_progress" }), reply({ status: "in_progress" }), reply({ entries: [first] })]);
    expect(await screen.findByText(/Preparando a transcrição/)).toBeTruthy();
    expect(await screen.findByText("Bom dia a todos.")).toBeTruthy();
    expect(screen.queryByText(/Preparando a transcrição/)).toBeNull();
    const calls = network.callsTo(route).length;
    await act(() => new Promise((resolve) => setTimeout(resolve, 40)));
    expect(network.callsTo(route)).toHaveLength(calls);
  });

  it("tells a recording without a Transcript, a failure, and silence apart", async () => {
    show([reply({ status: "unavailable" })]);
    expect(await screen.findByText("Esta gravação não tem transcrição.")).toBeTruthy();
    show([reply({ status: "failed" })]);
    expect((await screen.findByRole("alert")).textContent).toContain("O áudio não foi perdido");
    show([reply({ entries: [gap] })]);
    expect(await screen.findByText("Nenhuma fala foi encontrada nesta gravação.")).toBeTruthy();
  });

  it("does not promise the audio when a failed recording no longer has it", async () => {
    show([reply({ status: "failed" })], { audio: "expired" });
    expect((await screen.findByRole("alert")).textContent).toBe("Não foi possível transcrever esta gravação.");
  });

  it("warns that the text is automatic, and that voices need checking only when they do", async () => {
    show([reply({ entries: [first] })]);
    expect(await screen.findByText(/Texto automático, ainda não revisado/)).toBeTruthy();
    expect(screen.queryByText(/Confira as vozes/)).toBeNull();
    show([reply({ entries: [first], voices_need_checking: true })]);
    expect(await screen.findByText(/Confira as vozes/)).toBeTruthy();
  });

  it("shows voices, times, gaps, and marks, and spoken markup only as text", async () => {
    show([reply({ entries: [first, second, gap, afterGap] })]);
    await screen.findByText("Voz A");
    expect(screen.getAllByRole("listitem").map((item) => item.textContent)).toEqual([
      "Voz A 0:00Bom dia a todos.",
      "Voz B 0:04Falas ao mesmo tempo<b>Bom dia</b>",
      "Sem áudio de 0:10 a 1:05",
      "Voz C 1:07Fala incompreensível",
    ]);
  });

  it("keeps the text readable, and offers nothing to play, once the audio is gone", async () => {
    show([reply({ entries: [first] })], { audio: "expired" });
    expect(await screen.findByText("Bom dia a todos.")).toBeTruthy();
    expect(screen.getByText("O áudio não está mais disponível. O texto continua aqui.")).toBeTruthy();
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("explains a failure to read the Transcript and lets the User try again", async () => {
    const network = show([errorReply(403, "forbidden"), reply({ entries: [first] })]);
    expect(await screen.findByRole("alert")).toBeTruthy();
    fireEvent.click(screen.getByText("Tentar de novo"));
    expect(await screen.findByText("Bom dia a todos.")).toBeTruthy();
    expect(network.callsTo(route)).toHaveLength(2);
  });
});

describe("listening to a turn", () => {
  const play = vi.fn(() => Promise.resolve());
  const createObjectURL = vi.fn(() => "blob:sound");

  beforeEach(() => {
    vi.spyOn(HTMLMediaElement.prototype, "play").mockImplementation(play);
    vi.spyOn(HTMLMediaElement.prototype, "pause").mockImplementation(() => undefined);
    vi.spyOn(HTMLMediaElement.prototype, "load").mockImplementation(() => undefined);
    vi.stubGlobal("URL", Object.assign(URL, { createObjectURL, revokeObjectURL: vi.fn() }));
  });

  afterEach(() => {
    vi.restoreAllMocks();
    play.mockClear();
    createObjectURL.mockClear();
  });

  const player = () => {
    const audio = document.querySelector("audio");
    if (audio === null) {
      throw new Error("no player");
    }
    return audio;
  };

  it("plays the segment from where the turn starts, and downloads each segment once", async () => {
    const asked: string[] = [];
    const fetcher: AudioFetcher = (url) => {
      asked.push(url);
      return Promise.resolve(new Response("sound", { status: 200 }));
    };
    show([reply({ entries: [first, second, gap, afterGap] })], { fetcher });

    fireEvent.click(await screen.findByRole("button", { name: /Voz C/ }));
    await waitFor(() => expect(player().src).toBe("blob:sound"));
    fireEvent.loadedMetadata(player());
    expect(player().currentTime).toBe(2.5);
    expect(play).toHaveBeenCalledTimes(1);
    expect(screen.getByRole("status").textContent).toBe("Áudio a partir de 1:07");

    fireEvent.click(screen.getByRole("button", { name: /Voz B/ }));
    await waitFor(() => expect(asked).toHaveLength(2));
    await waitFor(() => expect(player().src).toBe("blob:sound"));
    fireEvent.loadedMetadata(player());
    expect(player().currentTime).toBe(4);
    fireEvent.click(screen.getByRole("button", { name: /Voz A/ }));
    expect(player().currentTime).toBe(0);
    expect(asked).toEqual([2, 1].map((segment) => `/api/organizations/org-1/meetings/m-1/audio/segments/${segment}`));
  });

  it("plays only the last turn touched when two are touched in a row", async () => {
    const answers: ((response: Response) => void)[] = [];
    const fetcher: AudioFetcher = () => new Promise((resolve) => answers.push(resolve));
    show([reply({ entries: [first, afterGap] })], { fetcher });

    fireEvent.click(await screen.findByRole("button", { name: /Voz A/ }));
    fireEvent.click(screen.getByRole("button", { name: /Voz C/ }));
    answers[1]?.(new Response("second segment"));
    await waitFor(() => expect(player().src).toBe("blob:sound"));
    answers[0]?.(new Response("first segment"));
    await act(() => new Promise((resolve) => setTimeout(resolve, 10)));
    fireEvent.loadedMetadata(player());
    expect(player().currentTime).toBe(2.5);
    expect(createObjectURL).toHaveBeenCalledTimes(1);
  });

  it("says why when the audio expired meanwhile or cannot be played", async () => {
    const expired = () => new Response(JSON.stringify({ error: { code: "audio_expired" } }), { status: 410 });
    const replies = [expired(), new Response("not audio")];
    show([reply({ entries: [first] })], { fetcher: () => Promise.resolve(replies.shift() ?? expired()) });

    fireEvent.click(await screen.findByRole("button", { name: /Voz A/ }));
    expect((await screen.findByRole("alert")).textContent).not.toBe("");
    fireEvent.click(screen.getByRole("button", { name: /Voz A/ }));
    await waitFor(() => expect(player().src).toBe("blob:sound"));
    fireEvent.error(player());
    expect((await screen.findByRole("alert")).textContent).toContain("não conseguiu tocar");
  });
});
