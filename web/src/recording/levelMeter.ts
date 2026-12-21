const silence = 128;
const halfScale = 128;

/** The loudness of time-domain byte samples (centred on 128) as a number from 0 to 1. */
export function rmsLevel(samples: Uint8Array): number {
  if (samples.length === 0) {
    return 0;
  }
  let sum = 0;
  for (const sample of samples) {
    const centred = (sample - silence) / halfScale;
    sum += centred * centred;
  }
  return Math.min(1, Math.sqrt(sum / samples.length));
}

const fftSize = 1024;

/**
 * Reports the loudness of a stream about every animation frame, until the returned function is called.
 * Does nothing in a browser without the Web Audio API.
 */
export function watchLevel(stream: MediaStream, onLevel: (level: number) => void): () => void {
  if (typeof AudioContext === "undefined") {
    return () => undefined;
  }
  const context = new AudioContext();
  const analyser = context.createAnalyser();
  analyser.fftSize = fftSize;
  context.createMediaStreamSource(stream).connect(analyser);
  const samples = new Uint8Array(analyser.fftSize);
  let frame = 0;
  const tick = () => {
    analyser.getByteTimeDomainData(samples);
    onLevel(rmsLevel(samples));
    frame = requestAnimationFrame(tick);
  };
  frame = requestAnimationFrame(tick);
  return () => {
    cancelAnimationFrame(frame);
    void context.close();
  };
}
