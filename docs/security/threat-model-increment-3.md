# Threat Model: Increment 3

- **Status:** Approved by the project owner
- **Date:** 2026-12-15
- **Scope:** audio chunks, the recording device, pause and finish, the time limit, playback, discard, and expiry, as specified in issue #45
- **Not in scope:** any client (PWA or native app), audio kept on the phone before upload, transcription, and sharing. Review this model again before each of them is built.
- **Builds on:** `threat-model-increment-1.md` and `threat-model-increment-2.md`. Their mitigations, rate limits, and decisions still apply.

Severity reflects the impact if the threat succeeds with no mitigation. Ticket numbers show where each mitigation is implemented and tested.

## Assets

| Asset | Why it matters |
|---|---|
| Meeting audio | It holds everything said in the room, including Confidential Meetings |
| Chunk identity and order | They decide what the record contains and where its gaps are |
| The recording device's right to send | Whoever holds it can add audio to a meeting |
| Deletion of audio | LGPD and CA-12 require audio to be gone after its retention |

## Threats and mitigations

### Organization isolation

| ID | Threat | Severity | Mitigation | Tickets |
|---|---|---|---|---|
| ISO-8 | A query on chunks, segments, or audio state forgets the Organization filter | Critical | Scope in one place, cover every new table with Row-Level Security, and add its critical mutations | #48, #50, #52, #53, #54 |
| ISO-9 | A stored file is reached through a path built from client input | Critical | File locations come only from server-generated identifiers checked against the Organization; client values never reach a path | #48, #52 |

| ISO-10 | A background job reads more than it needs: the automatic stop sees every Organization's active recordings, and the expiry sees every Organization's audio | High | Narrow, read-only scopes that only the background jobs enter: the platform scope may only SELECT meetings in Recording or Paused and their recording confirmations (migration 0038); the audio expiry scope may only SELECT Recorded meetings whose audio is available (`in_audio_expiry_scope`, migration 0041). Every write runs in the scope of one Organization, and each policy has its critical mutations | #51, #54 |

### Recording device

| ID | Threat | Severity | Mitigation | Tickets |
|---|---|---|---|---|
| DEV-1 | Another session or device of the same Organization adds audio to a meeting | High | Starting returns a recording device secret, stored only as a hash and required on every chunk (decision D10) | #48 |
| DEV-2 | The previous device keeps sending after a takeover | Medium | A takeover replaces the secret; the old one is refused. Only the Meeting Organizer takes over, with an Audit Record | #49 |

### Integrity of the record

| ID | Threat | Severity | Mitigation | Tickets |
|---|---|---|---|---|
| INT-1 | A chunk is altered, or replaced by a later upload | High | TLS in transit, a SHA-256 checksum checked on arrival, and no overwrite: different bytes under the same identity are refused | #48 |
| INT-2 | A meeting with missing audio shows as complete | High | Gaps are computed by the platform from segments, pauses, and the recording's start and finish, never reported by the client. A finish whose segment ends before its last chunk or after the finish moment is refused | #50, #51 |
| INT-3 | Audio is added to a closed record | High | After finishing, only chunks declared missing are accepted; nothing after Recorded, the deadline, or a discard | #50, #51, #53 |
| INT-4 | A stored file is swapped with another chunk's file | Medium | Each chunk is encrypted with its identity (Organization, meeting, segment, number) as authenticated data, so a swapped file fails to open | #48 |

### Confidentiality

| ID | Threat | Severity | Mitigation | Tickets |
|---|---|---|---|---|
| ACC-6 | Someone who may not read a meeting listens to its audio | High | Playback uses the meetings read rule, and answers exactly as for a meeting that does not exist (decision D6) | #52 |
| ENC-1 | A copied disk, volume snapshot, or misplaced file exposes audio | High | AES-256-GCM per chunk with a key held in the server settings, never in the database or next to the audio (decision D11) | #48 |
| AUD-6 | An Audit Record about audio exposes content | Medium | Identifiers only (decision D7) | #49, #50, #51, #53, #54 |

### Deletion

| ID | Threat | Severity | Mitigation | Tickets |
|---|---|---|---|---|
| DEL-1 | Discarded or expired audio survives in backups | High | Audio is excluded from backups; only the database is backed up | #53, #54 |
| DEL-2 | A failure midway leaves part of the audio stored | Medium | Deletion removes files before marking the audio deleted, and is safe to repeat until it completes | #53, #54 |
| DEL-3 | Expiry stops running and audio outlives its retention | Medium | Expiry runs in the background on a schedule and logs each failure | #54 |

### Availability

| ID | Threat | Severity | Mitigation | Tickets |
|---|---|---|---|---|
| DOS-6 | Huge or endless chunks fill the disk or memory | High | Enforce the limits of decision D9, read request bodies with a hard limit, and refuse chunks past the deadline | #48, #51 |

## Decisions

| ID | Question | Decision |
|---|---|---|
| D9 | What limits apply to audio? | Each chunk at most 5 MB; only `audio/mp4` and `audio/webm`; no chunk placed after the 1 hour 30 minute deadline; at most 120 chunks a minute per Membership. Values are adjusted with real usage |
| D10 | How does the platform know the recording device? | Starting or taking over returns a random secret once. The platform keeps its hash, and every chunk must present it |
| D11 | How is audio encrypted at rest? | AES-256-GCM per chunk with a key from the server settings, bound to the chunk's identity. Key rotation is out of scope |

## Addendum 2026-12-21: backend changes of ticket #68

Documents what ticket #68 changed under INT-2 and INT-3. The approval status above is unchanged.

| Threat | What changed | Effect |
|---|---|---|
| INT-2 | A takeover closes every segment the previous device left open, at what the server holds: each segment keeps the chunks up to the highest number held and ends where its audio ends | The audio the old device never sent is a gap computed by the platform, not a claim of the new device |
| INT-2 | A segment the platform closes records the chunk numbers it will never get; they do not count toward completeness, and the segment is split at each one when coverage is computed | A missing chunk in the middle shows as a gap and does not keep the meeting in Uploading forever |
| INT-3 | Chunks for a segment the platform closed are refused while the meeting records, and the chunk numbers recorded as never to come are refused while it uploads | Audio cannot be added to a segment after the platform declared it closed |
| INT-3 | A takeover returns `next_segment`, one above the highest closed segment, and the new device numbers its segments from it | The new device cannot reuse a closed segment |
| INT-2 | A finish keeps the segments already closed; it does not overwrite their declaration | The client cannot widen a closed segment by declaring it again |

## Accepted residual risks

Accepted by the project owner on 2026-12-15.

| ID | Risk | Why it is accepted now | Revisit |
|---|---|---|---|
| R1 | Whoever controls an ordinary User's mailbox can take over that User and listen to their Department's meetings | Accepted for the MVP by the project owner on 2026-12-15 | Before transcription |
| R3 | A server operator holds the audio key and can listen to audio | Encryption protects copies of the disk, not the running server | Before transcription |
| R4 | During an Admin Recovery Hold, the User keeps listening to their Departments' meetings | The hold withholds admin powers only; normal work continues by design | Before transcription |
| R6 | A disk failure loses audio not yet transcribed, because audio is not backed up | Real deletion outweighs recovery of 30-day audio | Before transcription |
