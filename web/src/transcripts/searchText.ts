/** Where a piece of text was found, as positions in the original text. `end` is not part of it. */
export interface TextRange {
  start: number;
  end: number;
}

interface FoldedText {
  text: string;
  /** For each position of `text`, the position in the original text it came from, and one last for its end. */
  origins: number[];
}

const accents = /\p{M}/gu;
const spaces = /\s+/gu;

const foldCharacter = (character: string) => character.normalize("NFD").replace(accents, "").toLowerCase();

function fold(original: string): FoldedText {
  let text = "";
  const origins: number[] = [];
  let position = 0;
  for (const character of original) {
    const folded = foldCharacter(character);
    text += folded;
    for (let index = 0; index < folded.length; index += 1) {
      origins.push(position);
    }
    position += character.length;
  }
  origins.push(original.length);
  return { text, origins };
}

/** Finds every place where `words` are said in `text`, one after the other, whatever the case and the accents. */
export function findWords(text: string, words: string): TextRange[] {
  const wanted = fold(words.trim().replace(spaces, " ")).text;
  if (wanted === "") {
    return [];
  }
  const { text: folded, origins } = fold(text);
  const found: TextRange[] = [];
  for (let at = folded.indexOf(wanted); at !== -1; at = folded.indexOf(wanted, at + wanted.length)) {
    found.push({ start: origins[at] ?? 0, end: origins[at + wanted.length] ?? text.length });
  }
  return found;
}
