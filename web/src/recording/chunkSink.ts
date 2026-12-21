import type { ChunkSink } from "./segmentRecorder.ts";

/** A sink that drops every chunk. The recording screen uses it until chunks are stored and uploaded. */
export const discardingSink: ChunkSink = { accept: () => undefined };
