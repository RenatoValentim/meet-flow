# Threat Model: Increment 5

- **Status:** Approved by the project owner
- **Date:** 2026-12-25
- **Scope:** sending meeting audio to a speech-to-text provider, storing the Transcript, naming voices, correcting and reviewing the text, searching inside one Transcript, and deleting it, as specified in issue #83
- **Not in scope:** live text while recording (#77), meeting minutes, PDF, sharing, search across meetings, and any use of a language model. Review this model again before each of them is built.
- **Builds on:** the models of Increments 1 to 4. Their mitigations, rate limits, decisions, and accepted risks still apply.

Severity reflects the impact if the threat succeeds with no mitigation. Ticket numbers are filled in when the tickets exist.

## Assets

| Asset | Why it matters |
|---|---|
| The Transcript | It holds everything said in the room in a form that is searched, copied, and leaked far more easily than audio, and it has no expiry |
| Audio at the provider | For the first time meeting audio leaves our server |
| The provider credential | Whoever holds it can read jobs and spend money in our name |
| Who said what | A sentence given to the wrong person can harm that person |

## Threats and mitigations

### Organization isolation

| ID | Threat | Severity | Mitigation | Tickets |
|---|---|---|---|---|
| ISO-11 | A query on Transcripts, turns, voices, or corrections forgets the Organization filter | Critical | Scope in one place, cover every new table with Row-Level Security, and add its critical mutations | #85, #89, #90 |
| ISO-12 | The background transcription job reads more than it needs | High | A narrow, read-only scope that only this job enters and that shows only meetings waiting for transcription. Every write runs in the scope of one Organization | #85 |
| ISO-13 | A result from the provider is stored in another meeting or Organization | Critical | Each job is tied on our side to one Organization and meeting before it is sent. A result is accepted only for a job we started, and values returned by the provider never choose where it is stored | #85 |

### Audio at the provider

| ID | Threat | Severity | Mitigation | Tickets |
|---|---|---|---|---|
| PRV-1 | The provider, or someone who breaks into it, learns whose meeting it is | High | Only audio and a random job identifier are sent. Never the title, agenda, participants, Organization, or file names that reveal them (decision D16) | #85, #95 |
| PRV-2 | Audio or text stays at the provider after the job | High | Temporary copies are deleted when the job ends, whether it succeeds or fails, and a storage expiry of at most one day removes what a failure leaves behind | #95 |
| PRV-3 | The provider uses the audio to train its models | High | Only a provider whose terms exclude training on our data is accepted, with any opt-out turned on and recorded before real use (decision D17, LGPD-04) | #94, #95 |
| PRV-4 | Audio is processed in a country the client did not accept | High | The region is an explicit setting, and the server refuses to start with a region outside the approved list. Services that may route a request to another region are not used until nicfilms accepts it | #94, #95 |
| PRV-5 | The provider credential is stolen | High | It lives only in the server settings, never in the database, logs, or repository. It may only create, read, and delete transcription jobs and their temporary files, with a spending alert | #95 |
| PRV-6 | People are recorded without knowing that an outside provider processes the audio | High | The Recording Notice names the provider and the purpose. Transcription is turned on in production only after the notice is published (LGPD-01) | #96 |

### Integrity of the record

| ID | Threat | Severity | Mitigation | Tickets |
|---|---|---|---|---|
| INT-5 | Automatic text is taken as an accurate record | High | A visible warning stays until a person marks the Transcript as reviewed, and any later correction removes the mark | #85, #86, #92 |
| INT-6 | A correction hides what the platform first produced, or who changed it | High | The provider's text is stored once and never updated. Each correction keeps its author, moment, and previous value | #90, #91 |
| INT-7 | A sentence is attributed to the wrong person | High | The platform never suggests a name. Only a person names a voice, the change is reversible, and unnamed voices are shown as such | #86, #89, #91 |
| INT-8 | Two people correct the same Transcript and one silently erases the other's work | Medium | A correction based on an outdated version is refused, with a message that shows the current text | #90, #91, #92 |
| INT-9 | A repeated event creates a second Transcript or a second charge | Medium | One Transcript and one running job per meeting, enforced by the database | #85 |
| INT-10 | Missing audio reads as if nothing was said | High | Gaps computed by the platform appear in the Transcript in their place | #85, #86 |

### Confidentiality

| ID | Threat | Severity | Mitigation | Tickets |
|---|---|---|---|---|
| ACC-7 | Someone who may not read a meeting reads or searches its Transcript | High | Every Transcript route uses the meetings read rule, and answers exactly as for a meeting that does not exist (decision D6) | #85, #88 |
| ACC-8 | A reader without the right corrects, names, reviews, or retries | High | Those actions use the rule for editing the meeting, checked on every request | #87, #89, #90, #91, #92 |
| ENC-2 | A copied database or backup exposes the text of every meeting | High | Turn text, corrections, and voice names are encrypted with a key held in the server settings, bound to their meeting (decision D18) | #85, #89, #90 |
| AUD-7 | Text, names, or search words end up in logs or Audit Records | High | Audit Records carry identifiers only (decision D7). Provider errors are logged by code, never by body. Search words are never put in a URL | #85, #87, #88, #89, #90, #92, #95 |
| WEB-5 | Spoken or typed text runs as code in a reader's browser | High | Text is always rendered as text. Raw HTML is already forbidden by lint, and the Content Security Policy blocks foreign scripts (decision D14) | #86, #88 |

### Deletion

| ID | Threat | Severity | Mitigation | Tickets |
|---|---|---|---|---|
| DEL-4 | A result that arrives late brings back a Transcript after a discard | High | Discarding cancels the job, and a result is refused when the audio is no longer Available | #85, #93 |
| DEL-5 | The Organizer believes the text was erased when it was not, or the reverse | High | Discarding asks each time what to erase: only the audio, or the audio and the Transcript. Nothing is preselected, the screen says it cannot be undone, and the Audit Record says which was chosen | #93 |
| DEL-6 | Deleting the Transcript leaves its corrections or voice names behind | Medium | The Transcript and everything that depends on it are deleted in one transaction | #89, #90, #91, #93 |

### Availability and cost

| ID | Threat | Severity | Mitigation | Tickets |
|---|---|---|---|---|
| DOS-7 | Repeated retries run up the provider's bill | Medium | The limits of decision D19 | #87 |
| DOS-8 | A provider outage loses Transcripts or blocks the product | Medium | Jobs wait in the database and are retried with growing intervals. Recording, listening, and reading never depend on the provider | #85, #87 |
| DOS-9 | Huge corrections or names fill the database | Medium | The size limits of decision D19 | #89, #90 |

## Decisions

| ID | Question | Decision |
|---|---|---|
| D16 | What does the provider receive? | The audio of one meeting, the language, and a random job identifier. Nothing else |
| D17 | Which provider may be used? | One whose terms exclude training on our data, that lets us delete audio and results, and that processes in a region the client accepted. Until nicfilms answers, only Brazil is accepted |
| D18 | How is the Transcript stored? | Encrypted at rest with AES-256-GCM and its own key from the server settings, never in the database. Losing the key loses every Transcript, so the key needs a safe copy outside the server. Search works inside one meeting only; searching across meetings needs a new decision |
| D19 | What limits apply? | At most 5 automatic attempts for a job, and 3 manual retries per meeting a day. A turn has at most 10,000 characters and a voice name 200. Values are adjusted with real usage |

## Accepted residual risks

Accepted by the project owner on 2026-12-25. R1, R3, R4, and R6 were due for review before transcription; R6 loses most of its weight, because the text is stored soon after the recording ends.

| ID | Risk | Why it is accepted now | Revisit |
|---|---|---|---|
| R1 | Whoever controls an ordinary User's mailbox can take over that User and read and listen to their Department's meetings | The User is notified of the recovery and other sessions end | Before production |
| R3 | A server operator holds the keys and can read Transcripts and listen to audio | Encryption protects copies of the disk and database, not the running server | Before production |
| R4 | During an Admin Recovery Hold, the User keeps reading their Departments' meetings | The hold withholds admin powers only; normal work continues by design | Before production |
| R6 | A disk failure loses audio that is not transcribed yet | Real deletion outweighs recovery of 30-day audio, and the time at risk is now short | Before production |
| R9 | The provider handles the audio in clear while it transcribes, and voices or spoken names may identify people | No transcription service works on encrypted audio. The contract, the region, and deletion after the job limit the exposure | When the provider is chosen |
| R10 | A deleted Transcript stays in encrypted database backups until they expire | Removing one record from a backup is not practical; the backup retention is the real deadline | When production backups are set up |
