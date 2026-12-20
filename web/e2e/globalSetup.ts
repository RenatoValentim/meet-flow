import { spawnSync } from "node:child_process";

export default function globalSetup(): void {
  const seeded = spawnSync("node", ["seed/run.ts"], { stdio: "inherit" });
  if (seeded.status !== 0) {
    throw new Error("seeding failed");
  }
}
