import { createHash } from "node:crypto";
import type { SeedApi } from "./apiClient.ts";

export interface SeededMeetings {
  organizerEmail: string;
  scheduledTitle: string;
  scheduledId: string;
  recordedTitle: string;
  recordedId: string;
  recordedSegments: number;
}

interface Meeting {
  id: string;
}

interface ChunkPlan {
  segment: number;
  offsetMs: number;
  endMs: number;
}

const realTimeMs = 4000;
const scheduledTitle = "Planejamento semanal";
const recordedTitle = "Reunião gravada com lacuna";
const plan: ChunkPlan[] = [
  { segment: 1, offsetMs: 0, endMs: 1000 },
  { segment: 2, offsetMs: 3200, endMs: 3800 },
];

function audioBytes(segment: number): Uint8Array<ArrayBuffer> {
  return new TextEncoder().encode(`seed audio segment ${segment}`);
}

async function sendChunk(
  apiUrl: string,
  base: string,
  token: string,
  secret: string,
  chunk: ChunkPlan,
): Promise<void> {
  const body = audioBytes(chunk.segment);
  const response = await fetch(`${apiUrl}${base}/audio/segments/${chunk.segment}/chunks/1`, {
    method: "PUT",
    headers: {
      Authorization: `Bearer ${token}`,
      "Content-Type": "audio/webm",
      "X-Chunk-SHA256": createHash("sha256").update(body).digest("hex"),
      "X-Chunk-Offset-Ms": String(chunk.offsetMs),
      "X-Recording-Device-Secret": secret,
    },
    body,
  });
  if (!response.ok) {
    throw new Error(`PUT chunk of segment ${chunk.segment} -> ${response.status} ${await response.text()}`);
  }
}

/**
 * Gives the organizer one scheduled meeting and one recorded meeting with two audio segments and a gap
 * between them, so the web client has something to list, open, and play. The platform refuses segment
 * ends later than the time that really passed, so the seed waits instead of declaring a long recording.
 */
export async function seedMeetings(
  api: SeedApi,
  apiUrl: string,
  options: { organizationId: string; departmentId: string; adminToken: string; organizerToken: string; organizerEmail: string },
): Promise<SeededMeetings> {
  const { organizationId, departmentId, adminToken, organizerToken, organizerEmail } = options;
  await api.call("POST", `/organizations/${organizationId}/recording-notices`, {
    bearer: adminToken,
    body: { text: "Esta reunião será gravada. Quem participa concorda com a gravação." },
  });
  const create = (title: string) =>
    api.call<Meeting>("POST", `/organizations/${organizationId}/departments/${departmentId}/meetings`, {
      bearer: organizerToken,
      body: { title, agenda: "", scheduled_at: null, confidential: false },
    });
  const scheduled = await create(scheduledTitle);
  const recorded = await create(recordedTitle);

  const base = `/organizations/${organizationId}/meetings/${recorded.id}`;
  const notice = await api.call<{ id: string }>("GET", `/organizations/${organizationId}/recording-notice`, {
    bearer: organizerToken,
  });
  const started = await api.call<{ recording_device_secret: string }>("POST", `${base}/recording`, {
    bearer: organizerToken,
    body: { notice_id: notice.id, present: [] },
  });
  const secret = started.recording_device_secret;
  const [first, second] = plan;
  if (first === undefined || second === undefined) {
    throw new Error("the seed plan needs two segments");
  }
  await sendChunk(apiUrl, base, organizerToken, secret, first);
  await new Promise((resolve) => setTimeout(resolve, realTimeMs));
  await sendChunk(apiUrl, base, organizerToken, secret, second);
  await api.call("POST", `${base}/finish`, {
    bearer: organizerToken,
    body: { segments: plan.map((chunk) => ({ segment: chunk.segment, chunks: 1, end_offset_ms: chunk.endMs })) },
  });

  return {
    organizerEmail,
    scheduledTitle,
    scheduledId: scheduled.id,
    recordedTitle,
    recordedId: recorded.id,
    recordedSegments: plan.length,
  };
}
