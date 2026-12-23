import { describe, expect, it } from "vitest";
import { FreshCodes, type UsedSteps } from "./freshCodes.ts";
import { totpCode } from "./totp.ts";

const secret = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ";

function fixture(startMs: number) {
  let nowMs = startMs;
  const sleeps: number[] = [];
  const stored: Record<string, number> = {};
  const used: UsedSteps = {
    read: () => ({ ...stored }),
    write: (steps) => Object.assign(stored, steps),
  };
  const codes = new FreshCodes({
    now: () => nowMs,
    sleep: (ms) => {
      sleeps.push(ms);
      nowMs += ms;
      return Promise.resolve();
    },
    used,
  });
  return { codes, sleeps, stored };
}

describe("FreshCodes", () => {
  it("gives the current code when the secret has not used this step", async () => {
    const { codes, sleeps } = fixture(59_000);
    await expect(codes.next(secret)).resolves.toBe("287082");
    expect(sleeps).toEqual([]);
  });

  it("waits for the next step when the API already accepted this one", async () => {
    const { codes, sleeps } = fixture(70_000);
    await codes.next(secret);

    const second = await codes.next(secret);

    expect(sleeps).toEqual([20_000 + 250]);
    expect(second).toBe(totpCode(secret, 90_000));
  });

  it("does not wait for a different secret", async () => {
    const { codes, sleeps } = fixture(70_000);
    await codes.next(secret);
    await codes.next("JBSWY3DPEHPK3PXP");
    expect(sleeps).toEqual([]);
  });

  it("remembers used steps in its store, shared between processes", async () => {
    const { codes, stored } = fixture(70_000);
    await codes.next(secret);
    expect(Object.values(stored)).toEqual([2]);
  });
});
