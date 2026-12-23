import { describe, expect, it } from "vitest";
import { exactObject, flag, listOf, nullable, number, object, oneOf, text, violations } from "./shape.ts";

describe("shape", () => {
  const meeting = object(
    { id: text, title: text, minutes: number, confidential: flag, status: oneOf("scheduled", "recording") },
    { note: text },
  );

  it("accepts a value with every required field and ignores fields it does not know", () => {
    expect(violations(meeting, { id: "1", title: "t", minutes: 3, confidential: false, status: "scheduled", extra: 1 })).toEqual([]);
  });

  it("accepts an optional field when present and when absent, never when it has the wrong type", () => {
    const base = { id: "1", title: "t", minutes: 3, confidential: false, status: "recording" };
    expect(violations(meeting, { ...base, note: "n" })).toEqual([]);
    expect(violations(meeting, base)).toEqual([]);
    expect(violations(meeting, { ...base, note: 4 })).toEqual(["$.note: expected a string, got a number"]);
  });

  it("names a removed or renamed field", () => {
    expect(violations(meeting, { id: "1", name: "t", minutes: 3, confidential: false, status: "scheduled" })).toEqual([
      "$.title: missing",
    ]);
  });

  it("names a field of the wrong type and a value outside an enumeration", () => {
    expect(violations(meeting, { id: 1, title: "t", minutes: "3", confidential: false, status: "paused" })).toEqual([
      "$.id: expected a string, got a number",
      "$.minutes: expected a number, got a string",
      '$.status: expected one of "scheduled", "recording", got "paused"',
    ]);
  });

  it("checks every element of a list and allows null only where declared", () => {
    const shape = object({ items: listOf(object({ at: nullable(text) })) });
    expect(violations(shape, { items: [{ at: null }, { at: "x" }] })).toEqual([]);
    expect(violations(shape, { items: [{ at: 1 }, {}] })).toEqual([
      "$.items[0].at: expected a string or null, got a number",
      "$.items[1].at: missing",
    ]);
  });

  it("flags a field it does not know only when the object is exact", () => {
    const value = { id: "1", extra: true };
    expect(violations(object({ id: text }), value)).toEqual([]);
    expect(violations(exactObject({ id: text }, { note: text }), value)).toEqual(["$.extra: unexpected field"]);
  });

  it("rejects a value that is not an object or a list", () => {
    expect(violations(meeting, null)).toEqual(["$: expected an object, got null"]);
    expect(violations(listOf(text), "x")).toEqual(["$: expected a list, got a string"]);
  });
});
