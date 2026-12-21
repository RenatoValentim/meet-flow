# Testing on a real iPhone through a tunnel

Some behavior only a real iPhone shows: recording with the screen locked, calls, Wake Lock in a Home Screen app. The phone needs HTTPS to reach your machine, so you open the local app through a `cloudflared` quick tunnel.

## Warning: seed data only

The tunnel puts the app on the public internet at an address anyone who learns it can open (threat OPS-3).

- Run it only against a database that holds **seed data** (`pnpm --dir web seed`). Never against a database with real people, real Organizations, real recordings, or real e-mail addresses.
- Use a database of its own, for example `meet_flow_web_iphone`, never the one you develop real data in.
- Start the tunnel only for the test session and stop it (Ctrl+C) when you finish. Every start gets a new random address; never reuse or share one.
- Seed passwords and authenticator secrets are in `web/.seed/state.json`. Do not paste them anywhere public. Delete the database after the session if you like.

## Steps

All commands run from the repository root. `cloudflared` must be installed; no Cloudflare account is needed.

```
seed (localhost) ──> start tunnel ──> restart API + web with the tunnel host ──> open it on the phone
```

1. Create the database and seed it on the usual origin (the seed talks to the API directly and needs Mailpit):

   ```sh
   docker exec meet-flow-db psql -U meet_flow -d postgres -c "CREATE DATABASE meet_flow_web_iphone"
   WEB_DATABASE=meet_flow_web_iphone web/scripts/api.sh        # terminal 1
   WEB_DATABASE=meet_flow_web_iphone pnpm --dir web seed       # terminal 2, about a minute; stop terminal 1 afterwards
   ```

2. Build the app and start the tunnel to the web server (the dev server uses a self-signed certificate, hence `--no-tls-verify`). Use the production build (`vite preview`), which sends the same security headers as production:

   ```sh
   pnpm --dir web exec vite build
   cloudflared tunnel --no-tls-verify --url https://localhost:5173    # terminal 3
   ```

   It prints an address like `https://random-words.trycloudflare.com`. Call that host `TUNNEL_HOST`.

3. Restart the API and the web server with the tunnel host:

   ```sh
   WEB_ORIGIN=https://TUNNEL_HOST WEB_DATABASE=meet_flow_web_iphone web/scripts/api.sh          # terminal 1
   WEB_ALLOWED_HOSTS=TUNNEL_HOST pnpm --dir web exec vite preview                               # terminal 4
   ```

4. Open `https://TUNNEL_HOST` on the phone and follow `docs/operations/iphone-test-script.md`.

## What must match the tunnel host

| Setting | Value | Why |
|---|---|---|
| `MEET_FLOW_PUBLIC_BASE_URL` (set by `scripts/api.sh` from `WEB_ORIGIN`) | `https://TUNNEL_HOST`, no trailing slash | The API accepts state-changing requests only from this origin, and e-mail links use it. A mismatch answers `origin_not_allowed` at sign-in |
| `WEB_ALLOWED_HOSTS` (Vite `allowedHosts`) | `TUNNEL_HOST` (comma-separated for more; a leading dot allows subdomains) | Vite refuses requests with an unknown `Host` header: "Blocked request. This host is not allowed" |
| Origin the browser sees | `https://`, no port | The session cookie is `__Host-meet_flow_session` with `Secure`: the browser stores it only on an HTTPS origin, and the API only sets it for an HTTPS public base URL |

The API keeps listening on `127.0.0.1:8090` and the web server proxies `/api` to it, so the tunnel exposes only the web server. Changing `MEET_FLOW_LISTEN_ADDRESS`, `MEET_FLOW_API_URL`, or `MEET_FLOW_WEB_PORT` (`web/vite.config.ts`) moves the ports; then point `--url` at the web port.

Do not use `vite dev` behind the tunnel: hot reload opens a `wss://localhost` socket the phone cannot reach.

## Verifying the tunnel without a phone

From any browser, open `https://TUNNEL_HOST/login`, sign in with a seed account (`member-1@seed.example`; password and authenticator secret in `web/.seed/state.json`). If sign-in answers "O aplicativo precisa ser recarregado", the public base URL does not match the host.

## Stopping

Ctrl+C `cloudflared`, the API, and the web server. The address dies with the tunnel. Optionally drop the database: `docker exec meet-flow-db psql -U meet_flow -d postgres -c "DROP DATABASE meet_flow_web_iphone"` and delete `web/.seed/`.
