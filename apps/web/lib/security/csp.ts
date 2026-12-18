/**
 * The Content-Security-Policy every page carries (Slice 7.1).
 *
 * Scripts run only with this request's nonce: Next.js puts it on its own
 * scripts, the root layout on the theme script, and 'strict-dynamic' lets
 * those load the app's chunks. An injected inline script, or one from
 * anywhere else, has no nonce and is refused. The nonce changes on every
 * request, which is why every page renders per request.
 *
 * Styles allow inline: React writes `style` attributes into the server
 * HTML, and a nonce can't cover an attribute. (A nonce in style-src would
 * also switch 'unsafe-inline' off, so it's left out.) Script is where the
 * damage is; style injection can't run code.
 */
export interface CspOptions {
  /** A fresh, unguessable value for this request. */
  nonce: string;
  /** The API's base URL as the browser calls it: a path or an absolute URL. */
  apiUrl: string;
  /** `next dev` needs eval for React's debugging aids; production never does. */
  dev: boolean;
}

export function buildCsp({ nonce, apiUrl, dev }: CspOptions): string {
  const connect = ["'self'"];
  const apiOrigin = absoluteOrigin(apiUrl);
  if (apiOrigin) connect.push(apiOrigin);

  const directives: Record<string, string[]> = {
    "default-src": ["'self'"],
    "script-src": [`'nonce-${nonce}'`, "'strict-dynamic'", ...(dev ? ["'unsafe-eval'"] : [])],
    "style-src": ["'self'", "'unsafe-inline'"],
    "img-src": ["'self'", "data:", "blob:"],
    "font-src": ["'self'"],
    "connect-src": connect,
    "object-src": ["'none'"],
    "base-uri": ["'none'"],
    "form-action": ["'self'"],
    "frame-ancestors": ["'none'"],
  };
  return Object.entries(directives)
    .map(([name, values]) => `${name} ${values.join(" ")}`)
    .join("; ");
}

/**
 * The origin of an absolute API URL, or null when the API is on the page's
 * own origin (a path like "/api/v1", which 'self' already covers).
 */
function absoluteOrigin(url: string): string | null {
  try {
    return new URL(url).origin;
  } catch {
    return null;
  }
}

/** 128 random bits, base64: a nonce no one can guess. */
export function newNonce(): string {
  const bytes = new Uint8Array(16);
  crypto.getRandomValues(bytes);
  return btoa(String.fromCharCode(...bytes));
}
