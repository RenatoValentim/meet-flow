import { afterEach } from "vitest";
import { takeContractViolations } from "./contractGuard.ts";

afterEach(() => {
  const violations = takeContractViolations();
  if (violations.length > 0) {
    throw new Error(`the web client and its test doubles broke the API contract:\n${violations.join("\n")}`);
  }
});
