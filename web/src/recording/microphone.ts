export type MicrophoneFailure = "denied" | "missing" | "unavailable";

/** Why the microphone could not be opened. */
export class MicrophoneError extends Error {
  readonly kind: MicrophoneFailure;

  constructor(kind: MicrophoneFailure) {
    super(kind);
    this.name = "MicrophoneError";
    this.kind = kind;
  }
}

export interface MicrophoneSource {
  getUserMedia(constraints?: MediaStreamConstraints): Promise<MediaStream>;
}

const deniedNames: readonly string[] = ["NotAllowedError", "SecurityError"];
const missingNames: readonly string[] = ["NotFoundError", "OverconstrainedError"];

function nameOf(error: unknown): string {
  return typeof error === "object" && error !== null && "name" in error && typeof error.name === "string" ? error.name : "";
}

function failureOf(error: unknown): MicrophoneFailure {
  const name = nameOf(error);
  if (deniedNames.includes(name)) {
    return "denied";
  }
  return missingNames.includes(name) ? "missing" : "unavailable";
}

function browserMicrophone(): MicrophoneSource | undefined {
  return "mediaDevices" in navigator ? navigator.mediaDevices : undefined;
}

const meetingAudio: MediaTrackConstraints = { echoCancellation: false, noiseSuppression: true, autoGainControl: false };

/**
 * Asks for the microphone with background noise reduced, but without echo cancellation: some phones then
 * switch to call audio, which muffles voices, and nothing plays while a meeting is recorded. Rejects with a
 * `MicrophoneError` that says whether it was refused, absent, or busy.
 */
export async function openMicrophone(source: MicrophoneSource | undefined = browserMicrophone()): Promise<MediaStream> {
  if (source === undefined) {
    throw new MicrophoneError("unavailable");
  }
  try {
    return await source.getUserMedia({ audio: meetingAudio });
  } catch (failure) {
    throw new MicrophoneError(failureOf(failure));
  }
}

/** Stops every track of a stream, which is what turns the microphone off. */
export function stopMicrophone(stream: { getTracks(): { stop(): void }[] }): void {
  for (const track of stream.getTracks()) {
    track.stop();
  }
}
