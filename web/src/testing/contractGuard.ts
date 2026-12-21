import { exchangeViolations, type Exchange } from "../api/contract.ts";

const observed: string[] = [];

/** Records what an exchange gets wrong against the contract; `takeContractViolations` hands it to the test run. */
export function guardExchange(exchange: Exchange): void {
  observed.push(...exchangeViolations(exchange));
}

export function takeContractViolations(): string[] {
  return observed.splice(0, observed.length);
}
