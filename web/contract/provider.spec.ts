import { expect, test } from "@playwright/test";
import { IDBFactory, IDBKeyRange } from "fake-indexeddb";
import { endpoints, pathOf, sessionCookieName } from "../src/api/contract.ts";
import { ApiError } from "../src/api/client.ts";
import type { LoginAttempt, Session } from "../src/auth/sessionApi.ts";
import type { AccountCreated, EmailProof, InvitationView } from "../src/invitations/invitationApi.ts";
import { countSegments, loadSegment } from "../src/meetings/audioApi.ts";
import { departmentsThatCanCreate, type Meeting, type ParticipantList, type Profile } from "../src/meetings/meetingsApi.ts";
import { openLocalStore } from "../src/recording/localStore.ts";
import type { RecordingNotice, StartedRecording, TakenOverRecording } from "../src/recording/recordingApi.ts";
import { RecordingQueue } from "../src/recording/recordingQueue.ts";
import type { Transcript } from "../src/transcripts/transcriptApi.ts";
import { allocate, authenticatorCode, authenticatorCodeFor, mailbox, state } from "../e2e/support.ts";
import { codeIn, invitationTokenIn, recoveryTokenIn } from "../seed/mailbox.ts";
import type { SeedAccount } from "../seed/state.ts";
import { ContractClient, exercisedEndpoints } from "./contractClient.ts";

const coveredByEndToEndOnly: readonly string[] = [
  "invitation membership",
  "recovery new password",
  "recovery new second factor",
  "recovery new second factor confirmation",
];

const audioBytes = new TextEncoder().encode("contract test audio");

Object.defineProperty(globalThis, "IDBKeyRange", { value: IDBKeyRange, configurable: true });

let client: ContractClient;

test.beforeEach(() => {
  client = new ContractClient();
});

test.afterEach(() => {
  expect(client.violations, "the API and the web client disagree on the contract").toEqual([]);
});

async function signIn(account: SeedAccount, secret: string): Promise<void> {
  const attempt = await client.api.post<LoginAttempt>("/login", { email: account.email, password: account.password });
  await client.api.post("/login/second-factor", { code: await authenticatorCodeFor(secret) }, { bearer: attempt.login_attempt_token });
}

async function rejection(promise: Promise<unknown>): Promise<ApiError> {
  const failure = await promise.catch((error: unknown) => error);
  expect(failure).toBeInstanceOf(ApiError);
  return failure as ApiError;
}

function secretOf(account: SeedAccount): string {
  if (account.totpSecret === null) {
    throw new Error(`${account.email} has no authenticator`);
  }
  return account.totpSecret;
}

test("a member signs in with the cookie, and the API tells who they are", async () => {
  const account = allocate("member");

  const anonymous = await rejection(client.api.get("/session"));
  expect(anonymous).toMatchObject({ status: 401, code: "authentication_required" });
  const wrongPassword = await rejection(client.api.post("/login", { email: account.email, password: "not the password" }));
  expect(wrongPassword).toMatchObject({ status: 401, code: "invalid_credentials" });

  const attempt = await client.api.post<LoginAttempt>("/login", { email: account.email, password: account.password });
  const wrongCode = await rejection(client.api.post("/login/second-factor", { code: "000000" }, { bearer: attempt.login_attempt_token }));
  expect(wrongCode).toMatchObject({ status: 401, code: "invalid_second_factor_code" });
  await client.api.post("/login/second-factor", { code: await authenticatorCode(account) }, { bearer: attempt.login_attempt_token });

  expect(client.lastSetCookie).toMatch(new RegExp(`^${sessionCookieName}=.+`));
  expect(client.lastSetCookie).toMatch(/;\s*HttpOnly/i);
  expect(client.lastSetCookie).toMatch(/;\s*Secure/i);
  expect(client.lastSetCookie).toMatch(/;\s*SameSite=Strict/i);
  expect(client.lastSetCookie).toMatch(/;\s*Path=\/(;|$)/i);
  expect(client.lastSetCookie).not.toMatch(/;\s*Domain=/i);

  const session = await client.api.get<Session>("/session");
  expect(session.active_organization_id).toBe(state.organizations["alfa"]?.id);

  await client.api.delete("/session");
  expect(client.lastSetCookie).toMatch(/Max-Age=0|Max-Age=-1|Expires=Thu, 01 Jan 1970/i);
  const afterSignOut = await rejection(client.api.get("/session"));
  expect(afterSignOut.status).toBe(401);
});

test("a member with two Organizations picks the active one", async () => {
  const account = allocate("multi");
  await signIn(account, secretOf(account));

  const before = await client.api.get<Session>("/session");
  expect(before.organizations).toHaveLength(2);
  const chosen = before.organizations[1];
  expect(chosen).toBeDefined();
  const after = await client.api.put<Session>("/session/active-organization", { organization_id: chosen?.id });
  expect(after.active_organization_id).toBe(chosen?.id);
  await client.api.delete("/session");
});

test("an organizer creates, records, finishes, and listens to a meeting", async () => {
  const account = allocate("member");
  await signIn(account, secretOf(account));
  const session = await client.api.get<Session>("/session");
  const organization = session.active_organization_id ?? "";
  expect(organization).not.toBe("");

  const profile = await client.api.get<Profile>(pathOf("profile", { organization }));
  const department = departmentsThatCanCreate(profile)[0];
  expect(department).toBeDefined();
  const notice = await client.api.get<RecordingNotice>(pathOf("recording notice", { organization }));

  const created = await client.api.post<Meeting>(pathOf("create meeting", { organization, department: department?.id ?? "" }), {
    title: `Contract ${Date.now()}`,
    agenda: "",
    scheduled_at: null,
    confidential: false,
  });
  const listed = await client.api.get<{ meetings: Meeting[] }>(pathOf("meetings", { organization }));
  expect(listed.meetings.map((meeting) => meeting.id)).toContain(created.id);
  const meetingPath = pathOf("meeting", { organization, meeting: created.id });
  expect((await client.api.get<Meeting>(meetingPath)).status).toBe("scheduled");

  const started = await client.api.post<StartedRecording>(`${meetingPath}/recording`, { notice_id: notice.id, present: [] });
  const store = await openLocalStore(new IDBFactory());
  const queue = new RecordingQueue({ api: client.api, store });
  await queue.begin({ meetingId: created.id, organizationId: organization, deviceSecret: started.recording_device_secret, startedAt: Date.now() });
  await queue.accept(created.id, { segment: 1, number: 1, offsetMs: 0, endOffsetMs: 20, blob: new Blob([audioBytes]), mediaType: "audio/webm" });
  await expect.poll(() => store.waiting(created.id)).toBe(0);
  expect((await client.api.post<Meeting>(`${meetingPath}/pause`)).status).toBe("paused");
  expect((await client.api.post<Meeting>(`${meetingPath}/resume`)).status).toBe("recording");
  await queue.end(created.id);
  await expect.poll(() => store.recording(created.id)).toBeUndefined();
  expect((await client.api.get<Meeting>(meetingPath)).status).toBe("recorded");

  expect(await countSegments(client.fetcher, organization, created.id)).toBe(1);
  const blob = await loadSegment(client.fetcher, organization, created.id, 1);
  expect(blob.size).toBe(audioBytes.length);
  const transcriptPath = pathOf("transcript", { organization, meeting: created.id });
  await expect.poll(async () => (await client.api.get<Transcript>(transcriptPath)).status, { timeout: 20_000 }).toBe("ready");
  const transcript = await client.api.get<Transcript>(transcriptPath);
  expect(transcript.entries.map((entry) => entry.turn?.segment)).toEqual([1]);
  expect((await client.api.post<Transcript>(pathOf("retry transcript", { organization, meeting: created.id }))).status).toBe("ready");
  const invited = await client.send(pathOf("participants", { organization, meeting: created.id }), {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ name: "Ana Souza", role: "Convidada" }),
  });
  expect(invited.status).toBe(201);
  const { participants } = await client.api.get<ParticipantList>(pathOf("participants", { organization, meeting: created.id }));
  expect(participants.map((participant) => participant.name)).toEqual(["Ana Souza"]);
  const voicePath = pathOf("name voice", { organization, meeting: created.id, voice: "A" });
  expect((await client.api.put<Transcript>(voicePath, { name: "Ana Souza" })).voices).toEqual([{ voice: "A", name: "Ana Souza" }]);
  expect((await client.api.delete<Transcript>(pathOf("unname voice", { organization, meeting: created.id, voice: "A" }))).voices).toEqual([{ voice: "A" }]);
  const turnPath = pathOf("correct turn", { organization, meeting: created.id, turn: "1" });
  const corrected = await client.api.put<Transcript>(turnPath, { text: "Texto corrigido.", version: 0 });
  expect(corrected.entries[0]?.turn).toMatchObject({ number: 1, version: 1, text: "Texto corrigido." });
  expect(await rejection(client.api.put<Transcript>(turnPath, { text: "Outro texto.", version: 0 }))).toMatchObject({ status: 409, code: "turn_changed" });
  const place = { organization, meeting: created.id };
  const parted = await client.api.post<Transcript>(pathOf("split turn", { ...place, turn: "1" }), { at: 5, version: 1 });
  expect(parted.entries.map((entry) => entry.turn?.text)).toEqual(["Texto", "corrigido."]);
  const given = await client.api.put<Transcript>(pathOf("give turn", { ...place, turn: "2" }), { voice: "", version: 1 });
  expect(given.voices.map(({ voice }) => voice)).toEqual(["A", "B"]);
  const joined = await client.api.post<Transcript>(pathOf("join turns", { ...place, turn: "1" }), { version: 2, next: 2, next_version: 2 });
  expect(joined.entries.map((entry) => [entry.turn?.voice, entry.turn?.text])).toEqual([["A", "Texto corrigido."]]);
  const reviewPath = pathOf("review transcript", place);
  const reviewed = await client.api.post<Transcript>(reviewPath, { revision: joined.revision });
  expect(reviewed.review?.by).toBeTruthy();
  const renamed = await client.api.put<Transcript>(voicePath, { name: "Ana Souza" });
  expect(renamed).toMatchObject({ needs_new_review: true, revision: joined.revision + 1 });
  expect(renamed.review).toBeUndefined();
  expect(await rejection(client.api.post<Transcript>(reviewPath, { revision: joined.revision }))).toMatchObject({ status: 409, code: "transcript_changed" });
  const discardPath = pathOf("discard audio", place);
  expect((await client.api.get<Meeting>(pathOf("meeting", place))).can_discard_audio).toBe(true);
  expect(await rejection(client.api.post<Meeting>(discardPath, {}))).toMatchObject({ status: 409, code: "transcript_choice_required" });
  expect((await client.api.post<Meeting>(discardPath, { transcript: "keep" })).audio_state).toBe("discarded");
  expect((await client.api.get<Transcript>(transcriptPath)).status).toBe("ready");
  const missing = await rejection(client.api.get<Meeting>(pathOf("meeting", { organization, meeting: "does-not-exist" })));
  expect(missing).toMatchObject({ status: 404, code: "meeting_not_found" });
  await client.api.delete("/session");
});

test("an organizer continues a recording on another device, which revokes the first device's secret", async () => {
  const account = allocate("member");
  await signIn(account, secretOf(account));
  const session = await client.api.get<Session>("/session");
  const organization = session.active_organization_id ?? "";
  const profile = await client.api.get<Profile>(
    pathOf("profile", { organization }),
  );
  const department = departmentsThatCanCreate(profile)[0]?.id ?? "";
  const notice = await client.api.get<RecordingNotice>(
    pathOf("recording notice", { organization }),
  );
  const created = await client.api.post<Meeting>(
    pathOf("create meeting", { organization, department }),
    {
      title: `Takeover ${Date.now()}`,
      agenda: "",
      scheduled_at: null,
      confidential: false,
    },
  );
  const meetingPath = pathOf("meeting", { organization, meeting: created.id });
  const started = await client.api.post<StartedRecording>(
    `${meetingPath}/recording`,
    { notice_id: notice.id, present: [] },
  );

  const taken = await client.api.post<TakenOverRecording>(
    pathOf("take over recording", { organization, meeting: created.id }),
  );

  expect(taken.meeting_id).toBe(created.id);
  expect(taken.next_segment).toBe(1);
  expect(taken.recording_device_secret).not.toBe(
    started.recording_device_secret,
  );
  const store = await openLocalStore(new IDBFactory());
  const queue = new RecordingQueue({ api: client.api, store });
  await queue.begin({
    meetingId: created.id,
    organizationId: organization,
    deviceSecret: started.recording_device_secret,
    startedAt: Date.now(),
  });
  await queue.accept(created.id, {
    segment: 1,
    number: 1,
    offsetMs: 0,
    endOffsetMs: 1,
    blob: new Blob([audioBytes]),
    mediaType: "audio/webm",
  });
  await expect
    .poll(() => queue.status(created.id)?.blocked)
    .toBe("not_recording_device");
  await queue.release(created.id);
  await queue.begin({
    meetingId: created.id,
    organizationId: organization,
    deviceSecret: taken.recording_device_secret,
    startedAt: Date.now(),
    segments: [{ segment: 99, chunks: 0, endOffsetMs: 0 }],
  });
  await queue.accept(created.id, {
    segment: 100,
    number: 1,
    offsetMs: 0,
    endOffsetMs: 1,
    blob: new Blob([audioBytes]),
    mediaType: "audio/webm",
  });
  await expect.poll(() => store.waiting(created.id)).toBe(0);
  await client.api.delete("/session");
});

test("a person follows an invitation to an account and asks for a password recovery link", async () => {
  const alfa = state.organizations["alfa"];
  const admin = state.accounts.find((account) => account.email === "admin-alfa@seed.example");
  expect(alfa).toBeDefined();
  expect(admin).toBeDefined();
  if (alfa === undefined || admin === undefined) {
    return;
  }
  await signIn(admin, secretOf(admin));
  const email = `contract-${Date.now()}@seed.example`;
  const invited = await mailbox.count(email);
  const invitation = await client.send(`/organizations/${alfa.id}/invitations`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ email, department_id: alfa.departmentId, role: "collaborator" }),
  });
  expect(invitation.status).toBe(201);
  await client.api.delete("/session");
  const token = invitationTokenIn(await mailbox.newest(email, invited));

  const base = `/invitations/${token}`;
  const view = await client.api.get<InvitationView>(base);
  expect(view.organization_name).toBe(alfa.name);
  const beforeCode = await mailbox.count(email);
  await client.api.post(`${base}/email-code`);
  const code = codeIn(await mailbox.newest(email, beforeCode));
  const wrongCode = await rejection(client.api.post(`${base}/email-code/confirmation`, { code: code === "000000" ? "111111" : "000000" }));
  expect(wrongCode).toMatchObject({ status: 401, code: "email_code_invalid" });
  const proof = await client.api.post<EmailProof>(`${base}/email-code/confirmation`, { code });
  expect(proof.has_login).toBe(false);
  const account = await client.api.post<AccountCreated>(
    `${base}/account`,
    { name: "Contract Person", job_title: "Tester", password: "a sturdy passphrase 42", second_factor: "email_code" },
    { bearer: proof.proof_token },
  );
  expect(account.second_factor).toBe("email_code");
  await client.api.post(`${base}/acceptance`, { code: "" }, { bearer: proof.proof_token });

  const beforeLink = await mailbox.count(email);
  await client.api.post("/password-recovery", { email });
  const link = recoveryTokenIn(await mailbox.newest(email, beforeLink));
  const recovery = await client.api.get<{ second_factor: string }>(pathOf("recovery link", { token: link }));
  expect(recovery.second_factor).toBe("email_code");
});

test("every endpoint of the contract is exercised here or by the end-to-end tests", () => {
  const unaccounted = endpoints
    .map((endpoint) => endpoint.name)
    .filter((name) => !exercisedEndpoints.has(name) && !coveredByEndToEndOnly.includes(name));
  expect(unaccounted).toEqual([]);
});
