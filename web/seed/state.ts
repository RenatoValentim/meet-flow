import type { SeededMeetings } from "./meetings.ts";
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

export type AccountKind = "admin" | "member" | "multi" | "emailcode";

export interface SeedAccount {
  kind: AccountKind;
  email: string;
  password: string;
  name: string;
  totpSecret: string | null;
  organizations: string[];
}

export interface SeedState {
  apiUrl: string;
  organizations: Record<string, { id: string; name: string; departmentId: string }>;
  meetings: SeededMeetings;
  platformAdmin: { email: string; password: string; totpSecret: string };
  accounts: SeedAccount[];
}

export const seedDirectory = join(dirname(fileURLToPath(import.meta.url)), "..", ".seed");
export const statePath = join(seedDirectory, "state.json");
export const usedStepsPath = join(seedDirectory, "used-steps.json");

export function loadState(path: string = statePath): SeedState {
  try {
    return JSON.parse(readFileSync(path, "utf8")) as SeedState;
  } catch {
    throw new Error("no seed data found; run `pnpm seed` in web/ first");
  }
}
