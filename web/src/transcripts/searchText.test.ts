import { describe, expect, it } from "vitest";
import { findWords } from "./searchText.ts";

const found = (text: string, words: string) => findWords(text, words).map(({ start, end }) => text.slice(start, end));

describe("findWords", () => {
  it("ignores case and accents on both sides", () => {
    expect(found("A reunião da REUNIAO, e a Reuniâo.", "reuniáo")).toEqual(["reunião", "REUNIAO", "Reuniâo"]);
    expect(found("Ação", "acao")).toEqual(["Ação"]);
  });

  it("returns the original text when accents are separate characters or a character has two halves", () => {
    const decomposed = "👍 reunia\u0303o boa";
    expect(found(decomposed, "reuniao")).toEqual(["reunia\u0303o"]);
    expect(found(decomposed, "boa")).toEqual(["boa"]);
    expect(found("reunia\u0303", "reunia")).toEqual(["reunia\u0303"]);
  });

  it("finds words said one after the other, whatever the spaces typed", () => {
    expect(found("O prazo final é hoje. Prazo é final.", "  prazo   final ")).toEqual(["prazo final"]);
  });

  it("finds nothing without words", () => {
    expect(findWords("Bom dia", "")).toEqual([]);
    expect(findWords("Bom dia", "   ")).toEqual([]);
    expect(findWords("", "dia")).toEqual([]);
  });

  it("treats every character typed as itself", () => {
    expect(found("Custa R$ 10 (dez).", "(dez).")).toEqual(["(dez)."]);
    expect(found("abc", ".")).toEqual([]);
    expect(found("aaaa", "aa")).toEqual(["aa", "aa"]);
  });
});
