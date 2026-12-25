import type { LoginAttempt, Session } from "../auth/sessionApi.ts";
import type { AccountCreated, EmailProof, InvitationView } from "../invitations/invitationApi.ts";
import type { Meeting, ParticipantList, Profile } from "../meetings/meetingsApi.ts";
import type { RecordingNotice, StartedRecording, TakenOverRecording } from "../recording/recordingApi.ts";
import type { Transcript } from "../transcripts/transcriptApi.ts";
import { exactObject, flag, listOf, nullable, number, object, oneOf, text, type Shape } from "./shape.ts";

export const sessionCookieName = "__Host-meet_flow_session";

const secondFactor = oneOf("authenticator_app", "email_code");
const organization = object({ id: text, name: text });
const code = exactObject({ code: text });

export const errorEnvelope = object({ error: object({ code: text, message: text }) });

const sessionShape: Shape<Session> = object({ expires_at: text, organizations: listOf(organization) }, { active_organization_id: text });
const loginAttemptShape: Shape<LoginAttempt> = object({ login_attempt_token: text, expires_at: text, second_factor: secondFactor });
const meetingShape: Shape<Meeting> = object(
  {
    id: text,
    department_id: text,
    title: text,
    agenda: text,
    scheduled_at: nullable(text),
    time_zone: text,
    status: oneOf("scheduled", "recording", "paused", "uploading", "recorded", "cancelled"),
    confidential: flag,
    audio_state: nullable(oneOf("available", "expired", "discarded")),
    audio_expires_at: nullable(text),
  },
  {
    can_discard_audio: flag,
    recording_deadline: text,
    recording: object({
      duration_ms: number,
      complete: flag,
      gaps: listOf(object({ start_ms: number, end_ms: number })),
    }),
  },
);
const participantsShape: Shape<ParticipantList> = object({
  participants: listOf(object({ id: text, internal: flag }, { membership_id: text, name: text, role: text })),
});

const transcriptShape: Shape<Transcript> = object(
  {
    status: oneOf("unavailable", "in_progress", "ready", "failed"),
    voices_need_checking: flag,
    can_retry: flag,
    can_correct: flag,
    revision: number,
    needs_new_review: flag,
    voices: listOf(object({ voice: text }, { name: text })),
    entries: listOf(
      object(
        { kind: oneOf("turn", "gap"), start_ms: number, end_ms: number },
        { turn: object({ number, version: number, voice: text, text, overlapping: flag, unintelligible: flag, segment: number, segment_offset_ms: number }) },
      ),
    ),
  },
  { retry_from: text, review: object({ at: text }, { by: text }) },
);
const profileShape: Shape<Profile> = object({ name: text, job_title: text, departments: listOf(object({ id: text, name: text, role: text })) });
const recordingNoticeShape: Shape<RecordingNotice> = object({ id: text, version: number, source: text, text, published_at: text });
const startedRecordingShape: Shape<StartedRecording> = object({ meeting_id: text, status: oneOf("recording"), recording_device_secret: text });
const takenOverRecordingShape: Shape<TakenOverRecording> = object({ meeting_id: text, recording_device_secret: text, next_segment: number });
const invitationShape: Shape<InvitationView> = object({ organization_name: text, role: text, invited_by: text, expires_at: text }, { department_name: text });
const emailProofShape: Shape<EmailProof> = object({ proof_token: text, has_login: flag });
const accountCreatedShape: Shape<AccountCreated> = object({ second_factor: secondFactor }, { authenticator_uri: text });
const recoveryViewShape = object({ expires_at: text, second_factor: secondFactor });
const storedChunkShape = object({
  segment: number,
  number: number,
  offset_ms: number,
  media_type: text,
  size_bytes: number,
  checksum: text,
  duplicate: flag,
});
const newFactorShape = object({ second_factor: secondFactor }, { authenticator_uri: text });

export type Method = "GET" | "POST" | "PUT" | "DELETE";

/**
 * One call the web client makes. `request` is the exact body the client sends (null: no body). `responses`
 * lists every success status the client accepts with the shape of its JSON body (null: no JSON to check).
 * A 4xx status always carries `errorEnvelope`; a 5xx may come from a proxy, and the client treats any 5xx body as unavailable.
 */
export interface Endpoint {
  name: string;
  method: Method;
  path: string;
  request: Shape<unknown> | null;
  responses: Readonly<Record<number, Shape<unknown> | null>>;
  /** Request headers the client must send besides the session, each with the form its value takes. */
  headers?: Readonly<Record<string, RegExp>>;
}

const chunkHeaders: Readonly<Record<string, RegExp>> = {
  "Content-Type": /^audio\/(mp4|webm)(;|$)/,
  "X-Chunk-SHA256": /^[0-9a-f]{64}$/,
  "X-Chunk-Offset-Ms": /^\d+$/,
  "X-Recording-Device-Secret": /\S/,
};

const sessionStartedShape = object({ session_token: text, expires_at: text }, { active_organization_id: text });

const meetingsPath = "/organizations/:organization/meetings/:meeting";

export const endpoints: readonly Endpoint[] = [
  { name: "login", method: "POST", path: "/login", request: exactObject({ email: text, password: text }), responses: { 200: loginAttemptShape } },
  {
    name: "second factor",
    method: "POST",
    path: "/login/second-factor",
    request: code,
    responses: { 201: sessionStartedShape },
  },
  { name: "session", method: "GET", path: "/session", request: null, responses: { 200: sessionShape } },
  {
    name: "active organization",
    method: "PUT",
    path: "/session/active-organization",
    request: exactObject({ organization_id: text }),
    responses: { 200: sessionShape },
  },
  { name: "sign out", method: "DELETE", path: "/session", request: null, responses: { 204: null } },
  { name: "invitation", method: "GET", path: "/invitations/:token", request: null, responses: { 200: invitationShape } },
  { name: "invitation email code", method: "POST", path: "/invitations/:token/email-code", request: null, responses: { 204: null } },
  {
    name: "invitation email code confirmation",
    method: "POST",
    path: "/invitations/:token/email-code/confirmation",
    request: code,
    responses: { 200: emailProofShape },
  },
  {
    name: "invitation account",
    method: "POST",
    path: "/invitations/:token/account",
    request: exactObject({ name: text, job_title: text, password: text, second_factor: secondFactor }),
    responses: { 200: accountCreatedShape },
  },
  { name: "invitation acceptance", method: "POST", path: "/invitations/:token/acceptance", request: code, responses: { 201: sessionStartedShape } },
  {
    name: "invitation membership",
    method: "POST",
    path: "/invitations/:token/membership",
    request: exactObject({ name: text, job_title: text, password: text, code: text }),
    responses: { 201: null },
  },
  {
    name: "recovery request",
    method: "POST",
    path: "/password-recovery",
    request: exactObject({ email: text }),
    responses: { 202: object({ message: text }) },
  },
  { name: "recovery link", method: "GET", path: "/password-recovery/:token", request: null, responses: { 200: recoveryViewShape } },
  {
    name: "recovery new password",
    method: "POST",
    path: "/password-recovery/:token",
    request: exactObject({ password: text, code: text }),
    responses: { 204: null },
  },
  {
    name: "recovery new second factor",
    method: "POST",
    path: "/password-recovery/:token/new-second-factor",
    request: exactObject({ password: text, second_factor: secondFactor }),
    responses: { 200: newFactorShape, 204: null },
  },
  {
    name: "recovery new second factor confirmation",
    method: "POST",
    path: "/password-recovery/:token/new-second-factor/confirmation",
    request: code,
    responses: { 204: null },
  },
  { name: "profile", method: "GET", path: "/organizations/:organization/profile", request: null, responses: { 200: profileShape } },
  {
    name: "meetings",
    method: "GET",
    path: "/organizations/:organization/meetings",
    request: null,
    responses: { 200: object({ meetings: listOf(meetingShape) }) },
  },
  { name: "meeting", method: "GET", path: meetingsPath, request: null, responses: { 200: meetingShape } },
  {
    name: "create meeting",
    method: "POST",
    path: "/organizations/:organization/departments/:department/meetings",
    request: exactObject({ title: text, agenda: text, scheduled_at: nullable(text), confidential: flag }),
    responses: { 201: meetingShape },
  },
  {
    name: "recording notice",
    method: "GET",
    path: "/organizations/:organization/recording-notice",
    request: null,
    responses: { 200: recordingNoticeShape },
  },
  {
    name: "start recording",
    method: "POST",
    path: `${meetingsPath}/recording`,
    request: exactObject({ notice_id: text, present: listOf(text) }),
    responses: { 201: startedRecordingShape },
  },
  {
    name: "take over recording",
    method: "POST",
    path: `${meetingsPath}/recording-device`,
    request: null,
    responses: { 200: takenOverRecordingShape },
  },
  { name: "pause recording", method: "POST", path: `${meetingsPath}/pause`, request: null, responses: { 200: meetingShape } },
  { name: "resume recording", method: "POST", path: `${meetingsPath}/resume`, request: null, responses: { 200: meetingShape } },
  {
    name: "finish recording",
    method: "POST",
    path: `${meetingsPath}/finish`,
    request: exactObject({ segments: listOf(exactObject({ segment: number, chunks: number, end_offset_ms: number })) }),
    responses: { 200: meetingShape },
  },
  {
    name: "discard audio",
    method: "POST",
    path: `${meetingsPath}/discard-audio`,
    request: exactObject({}, { transcript: oneOf("keep", "erase") }),
    responses: { 200: meetingShape },
  },
  {
    name: "audio chunk",
    method: "PUT",
    path: `${meetingsPath}/audio/segments/:segment/chunks/:number`,
    request: null,
    responses: { 200: storedChunkShape, 201: storedChunkShape },
    headers: chunkHeaders,
  },
  { name: "transcript", method: "GET", path: `${meetingsPath}/transcript`, request: null, responses: { 200: transcriptShape } },
  { name: "retry transcript", method: "POST", path: `${meetingsPath}/transcript/retry`, request: null, responses: { 200: transcriptShape } },
  {
    name: "review transcript",
    method: "POST",
    path: `${meetingsPath}/transcript/review`,
    request: exactObject({ revision: number }),
    responses: { 200: transcriptShape },
  },
  {
    name: "name voice",
    method: "PUT",
    path: `${meetingsPath}/transcript/voices/:voice/name`,
    request: exactObject({ name: text }),
    responses: { 200: transcriptShape },
  },
  { name: "unname voice", method: "DELETE", path: `${meetingsPath}/transcript/voices/:voice/name`, request: null, responses: { 200: transcriptShape } },
  {
    name: "correct turn",
    method: "PUT",
    path: `${meetingsPath}/transcript/turns/:turn/text`,
    request: exactObject({ text, version: number }),
    responses: { 200: transcriptShape },
  },
  {
    name: "give turn",
    method: "PUT",
    path: `${meetingsPath}/transcript/turns/:turn/voice`,
    request: exactObject({ voice: text, version: number }),
    responses: { 200: transcriptShape },
  },
  {
    name: "split turn",
    method: "POST",
    path: `${meetingsPath}/transcript/turns/:turn/split`,
    request: exactObject({ at: number, version: number }),
    responses: { 200: transcriptShape },
  },
  {
    name: "join turns",
    method: "POST",
    path: `${meetingsPath}/transcript/turns/:turn/join`,
    request: exactObject({ version: number, next: number, next_version: number }),
    responses: { 200: transcriptShape },
  },
  { name: "participants", method: "GET", path: `${meetingsPath}/participants`, request: null, responses: { 200: participantsShape } },
  { name: "audio segment", method: "GET", path: `${meetingsPath}/audio/segments/:segment`, request: null, responses: { 200: null } },
];

const compiled = endpoints.map((endpoint) => ({
  endpoint,
  pattern: new RegExp(`^${endpoint.path.replace(/:[a-z]+/g, "[^/]+")}$`),
}));

/** The endpoint of the contract that a call to `path` (without the `/api` prefix; a query is ignored) reaches, if any. */
export function endpointFor(method: string, path: string): Endpoint | undefined {
  const bare = path.split("?")[0] ?? path;
  return compiled.find((candidate) => candidate.endpoint.method === method && candidate.pattern.test(bare))?.endpoint;
}

/** The URL path of the endpoint named `name` with its `:parameter` placeholders filled in. */
export function pathOf(name: string, parameters: Readonly<Record<string, string>> = {}): string {
  return endpointNamed(name).path.replace(/:([a-z]+)/g, (_match, parameter: string) =>
    encodeURIComponent(parameters[parameter] ?? `:${parameter}`),
  );
}

export function endpointNamed(name: string): Endpoint {
  const found = endpoints.find((endpoint) => endpoint.name === name);
  if (found === undefined) {
    throw new Error(`no endpoint named ${name} in the contract`);
  }
  return found;
}

export interface Exchange {
  method: string;
  path: string;
  requestBody: unknown;
  requestHeaders?: Headers;
  status: number;
  responseBody: unknown;
}

const clientErrorFloor = 400;
const serverErrorFloor = 500;

function problemsOf(shape: Shape<unknown>, value: unknown, label: string): string[] {
  return shape.check(value, "$").map((problem) => `${label}: ${problem}`);
}

/**
 * What an observed call gets wrong against the contract: an endpoint the contract does not know, a request body
 * that is not the one the client sends, a success status the client does not accept, or a body of the wrong shape.
 * Empty when the exchange conforms.
 */
export function exchangeViolations(exchange: Exchange): string[] {
  const label = `${exchange.method} ${exchange.path}`;
  const endpoint = endpointFor(exchange.method, exchange.path);
  if (endpoint === undefined) {
    return [`${label}: not an endpoint of the contract`];
  }
  const problems: string[] = [];
  if (endpoint.request === null) {
    if (exchange.requestBody !== undefined) {
      problems.push(`${label}: the contract sends no body`);
    }
  } else {
    problems.push(...problemsOf(endpoint.request, exchange.requestBody, `${label} request`));
  }
  for (const [name, form] of Object.entries(endpoint.headers ?? {})) {
    const value = exchange.requestHeaders?.get(name) ?? null;
    if (value === null || !form.test(value)) {
      problems.push(`${label}: header ${name} is ${value === null ? "missing" : "not in the form the contract needs"}`);
    }
  }
  if (exchange.status >= serverErrorFloor) {
    return problems;
  }
  if (exchange.status >= clientErrorFloor) {
    return [...problems, ...problemsOf(errorEnvelope, exchange.responseBody, `${label} error ${exchange.status}`)];
  }
  if (!(exchange.status in endpoint.responses)) {
    const accepted = Object.keys(endpoint.responses).join(" or ");
    return [...problems, `${label}: answered ${exchange.status}, the contract accepts ${accepted}`];
  }
  const shape = endpoint.responses[exchange.status];
  return shape === null || shape === undefined
    ? problems
    : [...problems, ...problemsOf(shape, exchange.responseBody, `${label} response ${exchange.status}`)];
}
