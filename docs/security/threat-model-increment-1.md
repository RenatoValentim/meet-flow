# Threat Model: Increment 1

- **Status:** Approved by the project owner
- **Date:** 2026-11-22
- **Scope:** Organizations, Departments, Users, Memberships, Invitations, roles, authentication, recovery, and Audit Records, as specified in issue #1
- **Not in scope:** meeting content, recordings, web and mobile clients, and production infrastructure. Review this model again before each of them is built.

Severity reflects the impact on Organization isolation, accounts, and the business if the threat succeeds with no mitigation. Ticket numbers show where each mitigation is implemented and tested.

## Assets

| Asset | Why it matters |
|---|---|
| Organization information | Isolation between Organizations is the product's core promise (CA-01) |
| Membership relationships | Revealing that a person works for another Organization is itself a leak |
| Passwords and second-factor secrets | They grant access to every Organization of a User |
| Sessions, Invitation tokens, and recovery tokens | Holding one can grant access directly |
| Organization Admin and Platform Admin powers | They control people, roles, and Organizations |
| Audit Records | They are the evidence of who did what (RNF-07) |
| Service availability | A small VPS is easy to exhaust |

## Actors

- Anonymous internet attacker and automated credential stuffing
- Malicious or curious User, Department Manager, or Organization Admin
- Former member whose access should have ended
- Attacker controlling a person's mailbox
- Social engineer impersonating an Organization or its Organization Contact
- Malicious or compromised Platform Admin
- Server operator, or an attacker with access to the VPS, database, or backups

## Entry points

- Public: login, second factor, Invitation acceptance, and password recovery
- Links delivered by email: Invitation, recovery, and Admin Recovery Hold cancellation
- Authenticated API, in one Active Organization
- Platform Admin operations
- Operational procedures: first Platform Admin and sole Platform Admin recovery
- Database, backups, logs, and CI

## Threats and mitigations

### Organization isolation

| ID | Threat | Severity | Mitigation | Tickets |
|---|---|---|---|---|
| ISO-1 | A User reaches another Organization by altering an identifier | Critical | Take the Organization from the session, never from the request. Use unpredictable identifiers. Answer as if the resource does not exist. Test every capability across Organizations and run mutation tests | #6 and all later tickets |
| ISO-2 | One query forgets the Organization filter | Critical | Apply scoping in one place. Add database-level enforcement (decision D4) | #6 |
| ISO-3 | Responses or timing reveal whether an email exists | High | Return identical responses. Hash a dummy password for unknown emails. Never make a request wait for email delivery | #6, #9, #15 |
| ISO-4 | An email, notification, or Audit Record mentions another Organization | High | Scope all content to a single Organization | #9, #16, #17 |
| ISO-5 | A client sets Organization, role, or status in a request body | High | Accept only explicit fields and reject unknown ones | #3 and all later tickets |

### Authentication

| ID | Threat | Severity | Mitigation | Tickets |
|---|---|---|---|---|
| AUTH-1 | Credential stuffing or password guessing | High | Mandatory second factor, common and leaked password list, Argon2id, and rate limits | #5, #6, #20 |
| AUTH-2 | Authenticator code guessed or replayed | High | Rate limits, a tolerance of one time step, and each code accepted only once | #3, #6, #20 |
| AUTH-3 | Email code guessed or reused | High | Random code, valid for 10 minutes, single use, at most 5 attempts | #8, #20 |
| AUTH-4 | Password is stolen and only the second factor stops the attacker | Medium | Alert the User by email after repeated second-factor failures | #20 |
| AUTH-5 | A half-finished login is used as a session | High | Password alone yields a separate 10-minute state that can only submit the second factor | #3, #6 |
| AUTH-6 | Second factor is silently replaced or downgraded | High | Changing it requires the current factor or the recovery flow. Admins cannot move to email codes | #11, #16 |
| AUTH-7 | Password hashes are stolen | High | Argon2id, starting at 19 MiB, 2 iterations, and 1 thread, tuned upward on the real VPS | #3 |
| AUTH-8 | Second-factor secrets are stolen from the database or a backup | High | Encrypt them with a key stored outside the database and its backups | #3 |

### Sessions

| ID | Threat | Severity | Mitigation | Tickets |
|---|---|---|---|---|
| SES-1 | Session tokens are stolen from the database | High | Use 256-bit random tokens and store only their hash | #3 |
| SES-2 | A stolen 30-day session performs critical admin actions | High | Require a recent second factor for critical actions (decision D5) | #11 |
| SES-3 | Suspended people keep access through an open session | High | Evaluate current state on every request | #6, #12 |
| SES-4 | Session fixation | Medium | Issue a new token only after full authentication | #3 |
| SES-5 | Tokens leak through logs or URLs | High | Never place session tokens in URLs. Redact all tokens, codes, and passwords from logs | #3 |

### Invitations and recovery

| ID | Threat | Severity | Mitigation | Tickets |
|---|---|---|---|---|
| INV-1 | A forwarded Invitation link lets someone else accept | High | Require a code sent to the invited email (decision D1) | #5, #8 |
| INV-2 | Corporate mail scanners open and consume single-use links | Medium | Opening a link consumes nothing. Only an explicit submission does | #5, #15 |
| INV-3 | A token is used twice in a race | High | Consume tokens atomically | #5, #8, #15 |
| INV-4 | A forged host header puts an attacker's domain in email links | High | Build links only from configured base URLs | #5, #15 |
| INV-5 | An Invitation resets an existing User's credentials and skips the second factor | High | Invitations never change credentials outside the recovery rules, including for a Dormant User | #9, #15 |
| INV-6 | Email bombing through Invitations or recovery | Medium | Limits per email, inviter, and Organization | #20 |
| REC-1 | Mailbox takeover of an ordinary User | High | Notification and session reset. Remaining risk is accepted (R1) | #15, #16 |
| REC-2 | Mailbox takeover of an Organization Admin | Critical | Admin Recovery Hold on **every** Organization where the User is admin. A new recovery never shortens a running hold | #16 |
| REC-3 | A reused corporate mailbox recovers a former person's User | High | Remaining risk is accepted until login email change exists (R2) | #15, #16 |
| REC-4 | Hold cancellation is abused to suspend an admin | Medium | Single-use link, Audit Record, and reactivation by another admin or the Organization Contact process | #16 |

### Privilege

| ID | Threat | Severity | Mitigation | Tickets |
|---|---|---|---|---|
| PRIV-1 | A Department Manager escalates a role or acts on another Department | High | One Access policy, denied by default, covered by property-based and mutation tests | #10 |
| PRIV-2 | An Organization Admin assigns themselves to a Department to read its content | High | Keep it visible and traceable (decision D3) | #10 |
| PRIV-3 | A Platform Admin invites an accomplice as Organization Admin and reaches content | Critical | Require Organization Contact confirmation (decision D2) | #17 |
| PRIV-4 | A social engineer convinces nicfilms to appoint a new admin | High | Same confirmation as PRIV-3 | #17 |
| PRIV-5 | A Platform Admin replaces the Organization Contact to bypass that confirmation | Critical | Protect changes to the Organization Contact (decision D2) | #4, #17 |
| PRIV-6 | The first Platform Admin procedure is abused | High | It works only when no Platform Admin exists and is not reachable over the network | #3 |
| PRIV-7 | The sole Platform Admin recovery becomes a back door | High | Keep it outside the application, require written authorization, and audit it | #18 |
| PRIV-8 | An Organization Auditor changes something | Medium | Read-only role with no Department Assignment | #11 |

### Audit and operations

| ID | Threat | Severity | Mitigation | Tickets |
|---|---|---|---|---|
| AUD-1 | Audit Records are altered or deleted | High | Append-only, with no update or delete permission for the application | #4 |
| AUD-2 | User-supplied text forges or corrupts Audit Records | Low | Store structured fields and escape on output | #4 |
| AUD-3 | Logs capture personal data or secrets | High | Log identifiers instead of personal data, with redaction tested | #3 |
| OPS-1 | A server operator reads the database directly | High | Restrict and record server access. Remaining risk is accepted for now (R3) | Before production |
| OPS-2 | Backups are stolen | High | Encrypt backups and store them outside the VPS | Before production |

### Availability

| ID | Threat | Severity | Mitigation | Tickets |
|---|---|---|---|---|
| DOS-1 | Password hashing exhausts VPS memory or CPU | High | Limit concurrent hashing and check rate limits before hashing | #3, #20 |
| DOS-2 | Oversized or slow requests | Medium | Body size limits and timeouts | #3 |
| DOS-3 | An attacker locks a victim out with failed logins | Medium | Limit by email and IP first. Account-wide limits are temporary, never permanent | #20 |
| DOS-4 | Forged IP headers evade limits | High | Trust forwarded headers only from the configured proxy | #20 |

## Rate limits

Initial values, to be adjusted with real usage. Counters survive restarts and apply equally to unknown emails, so a limit never reveals whether an account exists. Limited responses say when to try again.

| Flow | Counted by | Limit | Window |
|---|---|---|---|
| Login failures | Email and IP | 5 | 15 minutes |
| Login failures | Email | 20 | 1 hour |
| Login failures | IP | 50 | 15 minutes |
| Second-factor failures | Login attempt | 5, then login restarts | 10 minutes |
| Second-factor failures | User | 10, with an email alert | 1 hour |
| Email code sends | User | 3 | 15 minutes |
| Recovery requests | Email | 3 | 1 hour |
| Recovery requests | IP | 10 | 1 hour |
| Invitation acceptance failures | IP | 20 | 1 hour |
| Invitation code failures | Invitation | 5, then a new code is required | 10 minutes |
| Invitations sent | Inviter | 30 | 1 hour |
| Invitations sent | Organization | 100 | 1 day |

## Decisions

| ID | Question | Decision |
|---|---|---|
| D1 | How does a new person prove they own the invited email? The link alone does not stop forwarding | Add one step: a code sent to the invited email |
| D2 | How do we stop a Platform Admin from appointing an admin alone? | The Organization Contact confirms through a link sent to their registered email. Changing the Organization Contact notifies the previous one and takes effect after 72 hours |
| D3 | An Organization Admin can assign themselves to a Department and read its content. Do we allow it? | Allow it, because a sole admin may need it, with an Audit Record and a notice to that Department's Managers |
| D4 | Do we add database-level Organization isolation? | Yes, using Postgres Row-Level Security as a second barrier |
| D5 | Do critical admin actions require a recent second factor? | Yes, within the last 15 minutes, only for granting or removing Organization roles |

## Accepted residual risks

Accepted by the project owner on 2026-11-22.

| ID | Risk | Why it is accepted now | Revisit |
|---|---|---|---|
| R1 | Whoever controls an ordinary User's mailbox can take over that User | The owner chose self-service recovery to avoid support friction | Meetings increment, when Department content exists |
| R2 | A reused corporate mailbox can recover a former person's User and reach their other Organizations | Login email change is out of scope | When login email change is built |
| R3 | A server operator with database access can read data | There is no customer content yet | Before storing meeting content |
| R4 | During an Admin Recovery Hold, the User keeps normal Department access | Normal work continues by design | Meetings increment |

## Required before production

- TLS with HSTS, firewall, SSH by key only, and containers running without root
- SPF, DKIM, and DMARC on the sending domain
- Encrypted backups outside the VPS, with a tested restore
- Secrets kept outside the repository and images
- Penetration test with real tenant-isolation scenarios
