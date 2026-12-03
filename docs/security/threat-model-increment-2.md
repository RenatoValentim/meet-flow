# Threat Model: Increment 2

- **Status:** Proposed, awaiting approval by the project owner
- **Date:** 2026-12-03
- **Scope:** meetings, participants, the Recording Notice, and the start of recording, as specified in issue #30
- **Not in scope:** audio, transcripts, minutes, sharing, and clients. Review this model again before each of them is built.
- **Builds on:** `threat-model-increment-1.md`. Its mitigations, rate limits, and decisions still apply.

Severity reflects the impact if the threat succeeds with no mitigation. Ticket numbers show where each mitigation is implemented and tested.

## Assets

| Asset | Why it matters |
|---|---|
| Meeting details | Titles, agendas, and schedules reveal an Organization's plans |
| Confidential Meetings | Their existence among a few people is itself sensitive |
| Participant lists | They reveal who meets whom, including people outside the Organization |
| Recording Notice versions and confirmations | They are the evidence that people were told before recording (LGPD-01, CA-03) |

## Threats and mitigations

### Organization isolation

| ID | Threat | Severity | Mitigation | Tickets |
|---|---|---|---|---|
| ISO-6 | A query on meetings, participants, notices, or confirmations forgets the Organization filter | Critical | Scope in one place, cover every new table with Row-Level Security, and add its critical mutations | #32, #33, #36, #37 |
| ISO-7 | A Membership of another Organization is added as an internal participant | High | Accept only active Memberships of the meeting's Organization, and answer as if the identifier does not exist | #33 |

### Read access

| ID | Threat | Severity | Mitigation | Tickets |
|---|---|---|---|---|
| ACC-1 | A Collaborator, Department Reader, or Organization Auditor reads a Confidential Meeting | High | Decide reads in the Access policy, covered by property-based and mutation tests over the read table of #30 | #34 |
| ACC-2 | The meeting list returns more than the read rules allow | High | Test that every listed meeting is readable and every readable meeting is listed, including Confidential Meetings | #38 |
| ACC-3 | A response reveals that an unreadable meeting exists | Medium | Answer exactly as for a meeting that does not exist (decision D6) | #32, #34, #38 |
| ACC-4 | A person keeps reading or acting on a Department's meetings after losing their Department Assignment | High | Re-evaluate from current Department Assignments on every request | #32, #35, #37 |
| ACC-5 | A Department Reader, Organization Auditor, Organization Admin without a Department Assignment, or Platform Admin creates or starts a meeting | Medium | Require a current Department Manager or Collaborator Department Assignment in an active Department | #32, #37 |

### Recording Notice

| ID | Threat | Severity | Mitigation | Tickets |
|---|---|---|---|---|
| NOT-1 | A notice is changed after a confirmation, so the record no longer proves which text was given | High | Published versions are immutable, the application has no update or delete permission on them, and each confirmation references its version | #36, #37 |
| NOT-2 | Recording starts without a confirmation, or twice | High | Record the confirmation and move to Recording in one transaction that requires the Scheduled state | #37 |
| NOT-3 | A compromised Platform Admin replaces the default notice with misleading text | Medium | Each publication creates an Audit Record, and an Organization's own notice always takes precedence | #36 |

### Audit

| ID | Threat | Severity | Mitigation | Tickets |
|---|---|---|---|---|
| AUD-4 | An edit after recording starts leaves no trace | High | Every edit and participant added after the start creates an Audit Record | #37 |
| AUD-5 | An Audit Record exposes a Confidential Meeting's content to the Organization Auditor | High | Audit Records about meetings carry identifiers and field names, never titles, agendas, or participant names (decision D7) | #35, #36, #37 |

### Availability

| ID | Threat | Severity | Mitigation | Tickets |
|---|---|---|---|---|
| DOS-5 | Huge titles, agendas, notices, or participant lists exhaust storage or memory | Medium | Enforce the limits of decision D8 and state them before input | #32, #33, #36 |

## Decisions

| ID | Question | Decision |
|---|---|---|
| D6 | What does a person get for a meeting they cannot read? | The same answer as for a meeting that does not exist |
| D7 | What do Audit Records say about a meeting? | Who, when, the action, the meeting identifier, and the names of changed fields. Never content |
| D8 | What size limits apply? | Title 200 characters, agenda 10,000, notice 20,000, participant name and role 200 each, and 100 participants per meeting. Values are adjusted with real usage |

## Accepted residual risks

Proposed for acceptance by the project owner.

| ID | Risk | Why it is accepted now | Revisit |
|---|---|---|---|
| R1 | Whoever controls an ordinary User's mailbox can take over that User and read their Department's meetings | Meeting details are not recordings; the User is notified of recovery | Before storing audio or transcripts |
| R3 | A server operator with database access can read meeting details | Meeting details are not recordings or transcripts | Before storing audio or transcripts |
| R4 | During an Admin Recovery Hold, the User keeps reading their Departments' meetings | The hold withholds admin powers only; normal work continues by design | Before storing audio or transcripts |
| R5 | Audit Records show the Organization Admin and Organization Auditor that a Confidential Meeting exists and when it changed | Review of changes outweighs hiding existence; no content is exposed | When explicit Auditor authorization is built |
