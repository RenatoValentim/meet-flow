import { renderHook, waitFor } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { isStorageLow, lowStorageBytes, useLowStorage } from "./storage.ts";

const megabyte = 1024 * 1024;

describe("storage", () => {
  it("is low under 100 MB free", () => {
    expect(lowStorageBytes).toBe(100 * megabyte);
    expect(isStorageLow({ quota: 1000 * megabyte, usage: 901 * megabyte })).toBe(true);
    expect(isStorageLow({ quota: 1000 * megabyte, usage: 900 * megabyte })).toBe(false);
  });

  it("does not warn when the browser does not say", () => {
    expect(isStorageLow({})).toBe(false);
    expect(isStorageLow({ quota: 10 })).toBe(false);
  });

  it("warns once the browser's estimate shows little room", async () => {
    const storage = { estimate: () => Promise.resolve({ quota: 150 * megabyte, usage: 100 * megabyte }) };
    const { result } = renderHook(() => useLowStorage(storage));
    await waitFor(() => expect(result.current).toBe(true));
  });

  it("stays quiet without the storage API or when it fails", async () => {
    const missing = renderHook(() => useLowStorage(undefined));
    const failing = renderHook(() => useLowStorage({ estimate: () => Promise.reject(new Error("no")) }));
    await Promise.resolve();
    expect(missing.result.current).toBe(false);
    expect(failing.result.current).toBe(false);
  });
});
