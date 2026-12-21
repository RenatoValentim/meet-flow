import type { Page } from "@playwright/test";

export interface MicrophoneProbe {
  opened: number;
  live: number;
}

export interface WakeLockProbe {
  requested: number;
  held: number;
}

/**
 * Replaces the browser's microphone with an oscillator and counts how many of its tracks are still
 * live, so a test can tell whether the page really stopped capturing. The same fake serves WebKit and
 * Chromium, which have no common flag for a fake microphone.
 */
export async function installFakeMicrophone(page: Page, behaviour: "tone" | "denied" = "tone"): Promise<void> {
  await page.addInitScript((mode) => {
    const probe = { opened: 0, live: 0 };
    Object.defineProperty(window, "microphoneProbe", { value: probe });
    const tracks = new Set<MediaStreamTrack>();
    // eslint-disable-next-line @typescript-eslint/unbound-method
    const stopTrack = MediaStreamTrack.prototype.stop;
    MediaStreamTrack.prototype.stop = function stop(this: MediaStreamTrack) {
      if (tracks.delete(this)) {
        probe.live -= 1;
      }
      stopTrack.call(this);
    };
    if (typeof MediaRecorder === "undefined") {
      class FakeRecorder {
        static isTypeSupported = () => true;
        state = "inactive";
        mimeType = "audio/webm";
        ondataavailable: ((event: { data: Blob }) => void) | null = null;
        onstop: (() => void) | null = null;
        private timer: ReturnType<typeof setInterval> | undefined;
        start(timeslice: number) {
          this.state = "recording";
          this.timer = setInterval(() => this.ondataavailable?.({ data: new Blob(["chunk"], { type: this.mimeType }) }), timeslice);
        }
        stop() {
          clearInterval(this.timer);
          this.state = "inactive";
          this.ondataavailable?.({ data: new Blob(["tail"], { type: this.mimeType }) });
          this.onstop?.();
        }
      }
      Object.defineProperty(window, "MediaRecorder", { configurable: true, value: FakeRecorder });
    }
    Object.defineProperty(window, "interruptMicrophone", {
      value: () => {
        for (const track of tracks) {
          track.dispatchEvent(new Event("ended"));
        }
      },
    });
    Object.defineProperty(navigator, "mediaDevices", {
      configurable: true,
      value: {
        getUserMedia: () => {
          if (mode === "denied") {
            return Promise.reject(new DOMException("Permission denied", "NotAllowedError"));
          }
          const context = new AudioContext();
          const oscillator = context.createOscillator();
          oscillator.frequency.value = 440;
          const destination = context.createMediaStreamDestination();
          oscillator.connect(destination);
          oscillator.start();
          const stream = destination.stream;
          for (const track of stream.getTracks()) {
            probe.opened += 1;
            probe.live += 1;
            tracks.add(track);
          }
          return Promise.resolve(stream);
        },
      },
    });
  }, behaviour);
}

/** Makes the browser report that the microphone was taken away, as a phone call or a locked screen does. */
export function interruptMicrophone(page: Page): Promise<void> {
  return page.evaluate(() => (window as unknown as { interruptMicrophone: () => void }).interruptMicrophone());
}

export function liveTracks(page: Page): Promise<number> {
  return page.evaluate(() => (window as unknown as { microphoneProbe: MicrophoneProbe }).microphoneProbe.live);
}

/** Replaces the Screen Wake Lock API with a counting fake: how many locks were asked for and how many are held now. */
export async function installFakeWakeLock(page: Page): Promise<void> {
  await page.addInitScript(() => {
    const probe = { requested: 0, held: 0 };
    Object.defineProperty(window, "wakeLockProbe", { value: probe });
    Object.defineProperty(navigator, "wakeLock", {
      configurable: true,
      value: {
        request: () => {
          probe.requested += 1;
          probe.held += 1;
          const sentinel = new EventTarget() as EventTarget & { release: () => Promise<void> };
          let released = false;
          sentinel.release = () => {
            if (!released) {
              released = true;
              probe.held -= 1;
              sentinel.dispatchEvent(new Event("release"));
            }
            return Promise.resolve();
          };
          return Promise.resolve(sentinel);
        },
      },
    });
  });
}

export function heldWakeLocks(page: Page): Promise<number> {
  return page.evaluate(() => (window as unknown as { wakeLockProbe: WakeLockProbe }).wakeLockProbe.held);
}

export async function installLowStorage(page: Page): Promise<void> {
  await page.addInitScript(() => {
    Object.defineProperty(navigator, "storage", {
      configurable: true,
      value: { estimate: () => Promise.resolve({ quota: 500 * 1024 * 1024, usage: 450 * 1024 * 1024 }) },
    });
  });
}
