# meet-flow web client

React, Vite, TypeScript (strict), Ionic React in iOS mode, TanStack Query, pnpm. Tailwind is not used: Ionic already styles every component through CSS variables (`src/theme/variables.css`), and a second styling system would only fight its reset.

All interface text lives in `src/messages.ts` (Portuguese). Code, identifiers, and tests are English.

## Local development

The app and the API share one origin. The dev server proxies `/api` to the Go API and strips the prefix. The session cookie is `__Host-meet_flow_session` (`Secure`), so development runs on **https://localhost:5173** with a self-signed certificate (accept the browser warning once), and the API must be told that origin:

```sh
pnpm --dir web install --frozen-lockfile
docker exec meet-flow-db psql -U meet_flow -d postgres -c "CREATE DATABASE meet_flow_web"   # once, optional
WEB_DATABASE=meet_flow_web web/scripts/api.sh   # loads ../.env, sets MEET_FLOW_PUBLIC_BASE_URL=https://localhost:5173, migrates, serves on 127.0.0.1:8090
WEB_DATABASE=meet_flow_web pnpm --dir web seed  # Organizations, a Department each, and pools of members (needs Mailpit)
pnpm --dir web dev
```

- `scripts/api.sh` reads `MEET_FLOW_*` from the environment, or from `MEET_FLOW_ENV_FILE` (default: `.env` at the repository root). `WEB_DATABASE` swaps the database name in both URLs; without it the API uses the database in `.env`. `WEB_ORIGIN` overrides the public origin.
- Set `MEET_FLOW_TRANSCRIPTION_SERVICE=simulated` to see Transcripts: every finished recording gets made-up turns that say they are simulated. CI sets it, because the contract and end-to-end tests read a Transcript.
- `pnpm seed` creates a Platform Admin through `meet-flow create-first-platform-admin`, then everything else through the public API, reading email codes and links from Mailpit (`MEET_FLOW_MAIL_API_URL`, default `http://127.0.0.1:58025`). It writes `web/.seed/state.json` (gitignored; passwords and authenticator secrets of seed data) and is a no-op when that file exists. To seed again, reset the database and delete `web/.seed/`. It takes about a minute because the API accepts each authenticator code once per 30-second step.
- Seed accounts: `member-N@seed.example` (10, one Organization), `multi-N@seed.example` (4, two Organizations), `emailcode-N@seed.example` (3, code by email), `admin-alfa@` and `admin-beta@seed.example`. Password and secrets are in `.seed/state.json`.

## Checks

```sh
pnpm --dir web lint && pnpm --dir web typecheck && pnpm --dir web test   # also `make web-check`
pnpm --dir web e2e                                                      # Playwright, WebKit and Chromium, `make web-e2e`
pnpm --dir web audit
pnpm --dir web contract                                                 # API contract against the real API, `make web-contract`
```

`e2e` builds the app, serves it with `vite preview` (production headers), starts the API through `scripts/api.sh` unless one is already listening, seeds, and drives the real API and Postgres. CI does the same in `.github/workflows/web.yml`. Local hooks run `web-check` only when `web/` changed.

`E2E_BROWSER=webkit|chromium` runs one browser and `E2E_SHARD=2/8` one slice of the suite; CI runs every browser and slice as its own job (each with its own API, database and Mailpit) so that no required job passes the 5 minute budget. `scripts/api.sh` starts the API with `MEET_FLOW_TRUSTED_PROXY=127.0.0.1`, the address of the Vite proxy, and every test sends its own `X-Forwarded-For` (`clientAddress` in `e2e/support.ts`), so the per-client limits of the API (such as 10 recovery requests an hour) never add up across tests or reruns. Tests that spend a per-email limit take a `freshAccount()` instead of a seeded one. Production limits are untouched.

## Recording in end-to-end tests

`e2e/fakeMicrophone.ts` replaces the microphone with an oscillator (and Screen Wake Lock, and storage, when a test needs it) and counts the tracks still live, so a test can prove the page stopped capturing. Playwright's WebKit on Linux has no `MediaRecorder`; the fake adds a minimal one there. Real recording on an iPhone is checked by hand (ticket #69).

## Audio kept on the device (decision D15)

`src/recording/localStore.ts` is the only place audio or secrets stay on the phone: IndexedDB `meet-flow`, with the device secret of a recording that is not fully uploaded and the chunks the server has not confirmed. Chunks are stored as bytes, not Blobs, because Playwright's WebKit cannot write Blobs to IndexedDB. `recordingQueue.ts` writes each chunk before any upload, sends it with retries and backoff (1 s doubling to 30 s, or the server's `Retry-After`), deletes it on confirmation, sends `finish` as soon as the User ends the recording, and removes the recording when everything is confirmed. `ResumeUploads` restarts it when the app opens with a session. Signing out warns when audio is waiting, offers to send it first, and then deletes everything (LOC-2). End-to-end tests simulate a lost connection by aborting chunk uploads (`e2e/recordingFlow.ts`).

## Security headers (decision D14)

`server/securityHeaders.ts` is the single definition, used by `vite` and `vite preview` and to be mirrored by the production reverse proxy. Scripts are `'self'` only. `style-src` needs `'unsafe-inline'` because Ionic's web components add style elements and attributes at run time and a static build cannot carry a per-request nonce.

## Contract with the API (gate `contract-tests`)

The web client is the first external client of the API, so what it sends and expects back is written down once, in `src/api/contract.ts`: for each endpoint the client calls, its method and path, the exact request body, the success statuses it accepts, and the shape of the JSON it reads (`src/api/shape.ts` is a 100-line validator; no library, no broker, no hosted service). Types the client already uses (`Session`, `Meeting`, ...) are tied to those shapes at compile time: a field the client reads but the contract does not guarantee fails `typecheck`. The API may add fields; it may not remove or rename one, change a type, or change a success status. Request bodies are exact, because the API refuses unknown fields.

Both sides are checked against that one definition:

- **Client side, in `pnpm test`.** The fake network of the hook tests (`src/testing/fakeApi.tsx`) checks every call the client makes and every reply the tests invent against the contract, so a client that calls an unknown path, sends another body, or a double that answers with another shape fails the unit tests.
- **API side, in `pnpm contract`** (`contract/provider.spec.ts`, no browser). It runs the client's own API client, `audioApi`, and request helpers against the real Go API, Postgres and Mailpit: sign in with the session cookie (attributes checked), pick an Organization, create, record, finish and listen to a meeting, follow an invitation to an account, and request a password recovery link. Every exchange is checked, and a last test fails when an endpoint of the contract is neither exercised nor listed as covered by the end-to-end tests only.

CI runs the second in `.github/workflows/contract.yml` through the gate (`scripts/gates run ci contract-tests`). That workflow also triggers on `internal/**`, `cmd/**`, and `go.mod`/`go.sum`, which `web.yml` does not, so a change on the Go side runs it too. It needs no browser, and reuses the e2e environment: `scripts/api.sh`, the seed, Postgres and Mailpit.

When the client starts calling another endpoint, add it to `contract.ts` (the unit tests fail until it is there) and exercise it in `contract/provider.spec.ts`. The chunk upload (headers and statuses) and `finish` are in the contract, and `provider.spec.ts` drives them through the local queue (`RecordingQueue`) itself. Locally, use a database and a Mailpit of your own when other runs share the machine: the seed reads emails by recipient.

## iPhone testing

The install page (`/install`, `src/install/`) shows on iPhone browser tabs only. To try the app on a real iPhone through a `cloudflared` tunnel, see `docs/operations/iphone-tunnel.md` (seed data only) and `docs/operations/iphone-test-script.md`. `WEB_ALLOWED_HOSTS` lists extra hosts Vite accepts.
