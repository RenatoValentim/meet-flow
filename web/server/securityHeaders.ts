export interface SecurityHeaderOptions {
  development: boolean;
}

/**
 * The HTTP security headers of decision D14. The same function serves the Vite dev server, the Vite
 * preview used by end-to-end tests, and documents what a reverse proxy must send in production.
 * Development adds only what Vite's hot reload needs.
 *
 * Ionic's web components (Stencil) add `<style>` elements and `style` attributes at run time, and a
 * static build cannot give them a per-request nonce, so `style-src` needs `'unsafe-inline'`. Scripts
 * never do: injected script is the SES-6 threat, and an injected style cannot read the HttpOnly session.
 */
export function securityHeaders({ development }: SecurityHeaderOptions): Record<string, string> {
  const directives: Record<string, string[]> = {
    "default-src": ["'self'"],
    "script-src": development ? ["'self'", "'unsafe-inline'"] : ["'self'"],
    "style-src": ["'self'", "'unsafe-inline'"],
    "img-src": ["'self'"],
    "connect-src": development ? ["'self'", "wss://localhost:*"] : ["'self'"],
    "media-src": ["'self'", "blob:"],
    "worker-src": ["'self'"],
    "manifest-src": ["'self'"],
    "object-src": ["'none'"],
    "frame-ancestors": ["'none'"],
    "base-uri": ["'self'"],
    "form-action": ["'self'"],
  };
  return {
    "Content-Security-Policy": Object.entries(directives)
      .map(([name, sources]) => `${name} ${sources.join(" ")}`)
      .join("; "),
    "Referrer-Policy": "no-referrer",
    "Permissions-Policy": "microphone=(self)",
    "X-Content-Type-Options": "nosniff",
  };
}
