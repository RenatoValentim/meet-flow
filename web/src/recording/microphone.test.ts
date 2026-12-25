import { describe, expect, it } from "vitest";
import { MicrophoneError, openMicrophone, stopMicrophone } from "./microphone.ts";

function failing(name: string) {
  return { getUserMedia: () => Promise.reject(new DOMException("refused", name)) };
}

describe("microphone", () => {
  it("asks for less background noise, without the echo cancellation that muffles voices", async () => {
    const stream = { getTracks: () => [] } as unknown as MediaStream;
    let asked: MediaStreamConstraints | undefined;
    const source = {
      getUserMedia: (constraints?: MediaStreamConstraints) => {
        asked = constraints;
        return Promise.resolve(stream);
      },
    };

    await expect(openMicrophone(source)).resolves.toBe(stream);
    expect(asked).toEqual({ audio: { echoCancellation: false, noiseSuppression: true, autoGainControl: false } });
  });

  it.each([
    ["NotAllowedError", "denied"],
    ["SecurityError", "denied"],
    ["NotFoundError", "missing"],
    ["NotReadableError", "unavailable"],
    ["AbortError", "unavailable"],
  ])("tells %s apart as %s", async (name, kind) => {
    await expect(openMicrophone(failing(name))).rejects.toMatchObject({ kind });
    await expect(openMicrophone(failing(name))).rejects.toBeInstanceOf(MicrophoneError);
  });

  it("reports a browser without microphone access as unavailable", async () => {
    await expect(openMicrophone(undefined)).rejects.toMatchObject({ kind: "unavailable" });
  });

  it("stops every track", () => {
    const stopped: number[] = [];
    const track = (id: number) => ({ stop: () => stopped.push(id) });
    stopMicrophone({ getTracks: () => [track(1), track(2)] });
    expect(stopped).toEqual([1, 2]);
  });
});
