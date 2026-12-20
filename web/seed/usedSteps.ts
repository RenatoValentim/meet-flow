import { mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { dirname } from "node:path";
import type { UsedSteps } from "./freshCodes.ts";

/** Keeps the used steps in a JSON file so the seed and every Playwright process see each other's codes. */
export function fileUsedSteps(path: string): UsedSteps {
  const read = (): Record<string, number> => {
    try {
      return JSON.parse(readFileSync(path, "utf8")) as Record<string, number>;
    } catch {
      return {};
    }
  };
  return {
    read,
    write: (steps) => {
      mkdirSync(dirname(path), { recursive: true });
      writeFileSync(path, JSON.stringify({ ...read(), ...steps }));
    },
  };
}
