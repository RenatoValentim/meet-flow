import { createHash } from "node:crypto";
import { stepAt, totpCode } from "./totp.ts";

const stepMs = 30_000;
const marginMs = 250;

/** Remembers, per secret, the last time step whose code was handed out. */
export interface UsedSteps {
  read(): Record<string, number>;
  write(steps: Record<string, number>): void;
}

export interface FreshCodesDependencies {
  now: () => number;
  sleep: (ms: number) => Promise<void>;
  used: UsedSteps;
}

function keyOf(secret: string): string {
  return createHash("sha256").update(secret).digest("hex").slice(0, 16);
}

/**
 * Hands out TOTP codes the API will accept: it refuses a second code from a step it already accepted,
 * so a repeat request for the same secret waits for the next step.
 */
export class FreshCodes {
  private readonly dependencies: FreshCodesDependencies;

  constructor(dependencies: FreshCodesDependencies) {
    this.dependencies = dependencies;
  }

  async next(secret: string): Promise<string> {
    const { now, sleep, used } = this.dependencies;
    const key = keyOf(secret);
    const steps = used.read();
    const last = steps[key];
    if (last !== undefined && stepAt(now()) <= last) {
      await sleep((last + 1) * stepMs - now() + marginMs);
    }
    const moment = now();
    used.write({ [key]: stepAt(moment) });
    return totpCode(secret, moment);
  }
}
