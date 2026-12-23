import { act, renderHook, waitFor } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { useWakeLock, type WakeLockSource } from "./useWakeLock.ts";

class FakeSentinel extends EventTarget {
  released = false;
  release(): Promise<void> {
    this.released = true;
    this.dispatchEvent(new Event("release"));
    return Promise.resolve();
  }
}

function fakeSource(refuse = false) {
  const sentinels: FakeSentinel[] = [];
  const source: WakeLockSource = {
    request: () => {
      if (refuse) {
        return Promise.reject(new DOMException("low battery", "NotAllowedError"));
      }
      const sentinel = new FakeSentinel();
      sentinels.push(sentinel);
      return Promise.resolve(sentinel);
    },
  };
  return { source, sentinels };
}

function setVisibility(state: "visible" | "hidden") {
  Object.defineProperty(document, "visibilityState", { configurable: true, get: () => state });
  document.dispatchEvent(new Event("visibilitychange"));
}

describe("useWakeLock", () => {
  it("holds the lock while active and releases it when it stops", async () => {
    const { source, sentinels } = fakeSource();
    const { result, rerender } = renderHook(({ active }) => useWakeLock(active, source), { initialProps: { active: true } });
    await waitFor(() => expect(result.current.held).toBe(true));
    expect(sentinels).toHaveLength(1);

    rerender({ active: false });

    await waitFor(() => expect(result.current.held).toBe(false));
    expect(sentinels[0]?.released).toBe(true);
  });

  it("does not ask for the lock while inactive", () => {
    const { source, sentinels } = fakeSource();
    renderHook(() => useWakeLock(false, source));
    expect(sentinels).toHaveLength(0);
  });

  it("takes the lock again when the page comes back to the screen", async () => {
    const { source, sentinels } = fakeSource();
    const { result } = renderHook(() => useWakeLock(true, source));
    await waitFor(() => expect(result.current.held).toBe(true));

    await act(async () => {
      await sentinels[0]?.release();
    });
    expect(result.current.held).toBe(false);
    act(() => setVisibility("visible"));

    await waitFor(() => expect(result.current.held).toBe(true));
    expect(sentinels).toHaveLength(2);
  });

  it("reports a refusal and a browser without the feature as failed", async () => {
    const refused = renderHook(() => useWakeLock(true, fakeSource(true).source));
    const missing = renderHook(() => useWakeLock(true, undefined));
    await waitFor(() => expect(refused.result.current.failed).toBe(true));
    expect(missing.result.current.failed).toBe(true);
    expect(refused.result.current.held).toBe(false);
  });

  it("releases the lock when the screen goes away", async () => {
    const { source, sentinels } = fakeSource();
    const { result, unmount } = renderHook(() => useWakeLock(true, source));
    await waitFor(() => expect(result.current.held).toBe(true));
    unmount();
    expect(sentinels[0]?.released).toBe(true);
  });
});
