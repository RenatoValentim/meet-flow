# Data keys

`meet-flow serve` encrypts what it stores with keys that live only in its settings, never in the database. Each is the base64 encoding of 32 random bytes, for example from `openssl rand -base64 32`. Use a different value for each.

| Setting | Protects | If it is lost |
|---|---|---|
| `MEET_FLOW_TRANSCRIPT_KEY` | The text of every Transcript | **Every Transcript is lost for good.** The audio is deleted after 30 days, so it cannot be transcribed again |
| `MEET_FLOW_AUDIO_KEY` | The audio of the last 30 days | That audio cannot be heard or transcribed |
| `MEET_FLOW_SECOND_FACTOR_KEY` | The authenticator secrets of Users | Nobody can log in until they register a new authenticator |

- Keep a copy of each key outside the server, such as in a password manager, before the first real meeting. A database backup without its key is useless.
- Never keep a key next to a database backup: whoever finds both reads everything.
- Never change a key on a server that already holds data. The platform cannot re-encrypt what is stored.

## Transcription

`MEET_FLOW_TRANSCRIPTION_SERVICE` names the speech service. Empty, the default, transcribes nothing and the product works without Transcripts. `simulated` produces invented text that says it is simulated: use it only on a developer's machine.

Turning a service on transcribes only recordings that finish afterwards. The Recording Notice must name the service before it is turned on (threat PRV-6).
