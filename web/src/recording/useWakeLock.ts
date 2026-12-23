import { useEffect, useState } from "react";

export interface WakeLockHandle {
  release(): Promise<void>;
  addEventListener(type: "release", listener: () => void): void;
}

export interface WakeLockSource {
  request(type: "screen"): Promise<WakeLockHandle>;
}

function browserWakeLock(): WakeLockSource | undefined {
  return "wakeLock" in navigator ? navigator.wakeLock : undefined;
}

/**
 * Keeps the screen on while `active`. The browser drops the lock whenever the page is hidden, so it is
 * asked for again when the page is visible. `failed` is true while the lock is wanted but the browser
 * does not offer it or refused it, so the screen may turn off by itself.
 */
export function useWakeLock(active: boolean, source: WakeLockSource | undefined = browserWakeLock()) {
  const [held, setHeld] = useState(false);
  const [refused, setRefused] = useState(false);

  useEffect(() => {
    if (!active || source === undefined) {
      return;
    }
    let current = true;
    let handle: WakeLockHandle | null = null;

    const acquire = () => {
      if (handle !== null || document.visibilityState !== "visible") {
        return;
      }
      source.request("screen").then(
        (granted) => {
          if (!current) {
            void granted.release();
            return;
          }
          handle = granted;
          setHeld(true);
          setRefused(false);
          granted.addEventListener("release", () => {
            if (handle === granted) {
              handle = null;
              setHeld(false);
            }
          });
        },
        () => {
          if (current) {
            setRefused(true);
          }
        },
      );
    };

    acquire();
    document.addEventListener("visibilitychange", acquire);
    return () => {
      current = false;
      document.removeEventListener("visibilitychange", acquire);
      const releasing = handle;
      handle = null;
      setHeld(false);
      void releasing?.release();
    };
  }, [active, source]);

  return { held, failed: active && (source === undefined || refused) };
}
