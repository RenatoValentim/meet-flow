# Web app in production: security headers

The security headers of decision D14 are defined in `web/server/securityHeaders.ts`. Only the Vite dev server and `vite preview` send them. Whatever serves `web/dist` in production (a reverse proxy, a static host, a CDN) must send the same headers on every response, including `index.html`, the service worker, the manifest, and error pages.

`securityHeaders({ development: false })` is the production set:

| Header | Value |
|---|---|
| `Content-Security-Policy` | `default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self'; connect-src 'self'; media-src 'self' blob:; worker-src 'self'; manifest-src 'self'; object-src 'none'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'` |
| `Referrer-Policy` | `no-referrer` |
| `Permissions-Policy` | `microphone=(self)` |
| `X-Content-Type-Options` | `nosniff` |

- `script-src` stays `'self'` only. `style-src` needs `'unsafe-inline'` because Ionic's web components add styles at run time and a static build cannot carry a nonce.
- `connect-src 'self'` means the API must be served from the same origin as the app, under `/api` (the proxy strips the prefix, as Vite does). The web session cookie and the origin check of the API depend on that.
- The `development` variant only adds what Vite's hot reload needs. Never send it in production.
- When the definition changes, update this table in the same change. `web/e2e/security-headers.spec.ts` checks the preview server only, not the production host: check the production host with `curl -sI https://<host>/`.
