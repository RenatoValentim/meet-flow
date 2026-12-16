# Threat Model: Increment 4

- **Status:** Proposed, awaiting the project owner's approval
- **Date:** 2026-12-16
- **Scope:** the web client in `web/` (an installable PWA), the cookie session it uses, the security headers that protect it, and the audio it keeps on the phone before upload, as specified in the Increment 4 PRD
- **Not in scope:** administration screens, a native app, production hosting, transcription, and sharing. Review this model again before each of them is built.
- **Builds on:** the models of Increments 1 to 3. Their mitigations, rate limits, decisions, and accepted risks still apply.

Severity reflects the impact if the threat succeeds with no mitigation. Ticket numbers are filled in when the tickets exist.

## Assets

| Asset | Why it matters |
|---|---|
| The web session | Holding it acts as the User until the session ends, up to 30 days |
| Audio waiting on the phone | It is meeting content that has not reached the server yet |
| The recording device secret | Whoever holds it can add audio to the meeting |
| The app code served to the phone | Whoever changes it controls everything the User sees and sends |

## Threats and mitigations

### Session in the browser

| ID | Threat | Severity | Mitigation | Tickets |
|---|---|---|---|---|
| SES-6 | A script injected into the page reads the session and sends it elsewhere | Critical | The session lives only in an `HttpOnly` cookie that scripts cannot read (decision D12). A strict Content Security Policy allows only the app's own scripts and connections (decision D14). Raw HTML injection APIs are forbidden by lint | |
| SES-7 | Another site makes the User's browser send a request that changes data | High | `SameSite=Strict` on the cookie, and every cookie-authenticated request that changes data is refused when its `Origin` is not the public base URL (decision D13) | |
| SES-8 | The cookie travels without TLS or reaches another host | High | The `__Host-` cookie prefix: `Secure`, `Path=/`, and no `Domain`, so only this exact host receives it | |
| SES-9 | Signing out leaves the session usable | Medium | Signing out revokes the session on the server and clears the cookie | |
| SES-10 | A link that sends the User back after login goes to another site | Medium | Return paths after login are only internal app paths. Anything else falls back to the meeting list | |

### Page integrity

| ID | Threat | Severity | Mitigation | Tickets |
|---|---|---|---|---|
| WEB-1 | Another site frames the app and tricks the User into tapping its buttons | Medium | `frame-ancestors 'none'` in the Content Security Policy | |
| WEB-2 | A compromised or malicious npm package ships code into the app | High | Only established libraries, a frozen lockfile, and a dependency vulnerability audit in the `web/` CI workflow, as `govulncheck` does for Go | |
| WEB-3 | Invitation or recovery tokens in page URLs leak through the `Referer` header | Medium | `Referrer-Policy: no-referrer`, and the app loads nothing from other origins | |
| WEB-4 | The service worker serves another User's data, or stale data after sign out | High | The service worker caches only the app shell: static files with hashed names. API responses and audio are never cached | |

### Audio on the phone

| ID | Threat | Severity | Mitigation | Tickets |
|---|---|---|---|---|
| LOC-1 | Another app or site reads audio waiting on the phone | High | IndexedDB is isolated per origin, and the phone's own encryption protects it at rest. Each chunk is deleted as soon as the server confirms it (decision D15) | |
| LOC-2 | The next person on a shared phone finds audio or the device secret | Medium | Signing out deletes every local chunk and secret, after warning when chunks are still waiting and offering to send them first | |
| LOC-3 | A script injected into the page reads the device secret and sends chunks | Medium | The same Content Security Policy as SES-6. The secret only adds audio to one meeting, and the Organizer can take the recording over, which revokes it | |
| LOC-4 | Audio is silently lost before it reaches the server | High | Chunks are written to IndexedDB before upload, retried until confirmed, and a failed write shows an alert at once instead of continuing | |

### Microphone

| ID | Threat | Severity | Mitigation | Tickets |
|---|---|---|---|---|
| MIC-1 | The microphone keeps capturing after the User ends or leaves the recording | High | Ending, pausing, signing out, and leaving the recording screen stop every microphone track. `Permissions-Policy` allows the microphone only for the app itself | |

### Testing through a tunnel

| ID | Threat | Severity | Mitigation | Tickets |
|---|---|---|---|---|
| OPS-3 | The development tunnel exposes a server holding real data to the internet | High | Only seed data runs behind the tunnel. The tunnel runs only during a test session, with a random address | |

## Decisions

| ID | Question | Decision |
|---|---|---|
| D12 | How does the web client hold the session? | Confirming the second factor also sets `__Host-meet_flow_session`: `HttpOnly`, `Secure`, `SameSite=Strict`, `Path=/`, living as long as the session. The Bearer token keeps working for a native app |
| D13 | How are cookie-authenticated requests protected from other sites? | `SameSite=Strict`, plus refusal of any request that changes data when it carries the cookie and its `Origin` differs from `MEET_FLOW_PUBLIC_BASE_URL`. Requests with a Bearer token are not affected |
| D14 | Which security headers protect the app? | A Content Security Policy with `default-src 'self'`, scripts only from the app itself, `connect-src 'self'`, `media-src 'self' blob:`, and `frame-ancestors 'none'`. Style sources are set to the least the chosen component library needs. Also `Referrer-Policy: no-referrer`, `Permissions-Policy: microphone=(self)`, and `X-Content-Type-Options: nosniff`. End-to-end tests check that they are present |
| D15 | What stays on the phone, and for how long? | Only chunks not yet confirmed and the device secret of a recording in progress, in IndexedDB. Each chunk is deleted on confirmation. Everything is deleted on sign out |

## Accepted residual risks

Proposed for the project owner's approval.

| ID | Risk | Why it is accepted now | Revisit |
|---|---|---|---|
| R7 | Someone with the unlocked phone can listen to audio still waiting on it | The phone's own lock and encryption are the protection. Encrypting in the browser would keep the key on the same phone | Before production |
| R8 | iOS cuts the microphone when the screen locks, the side button is pressed, or a call arrives, which leaves a gap | A web page cannot prevent it. The gap is marked and recording resumes with one tap. A native app is the fallback | After the real iPhone test |
