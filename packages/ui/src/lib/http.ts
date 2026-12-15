/** Shared JSON request headers for fetch-based admin calls. */
export const jsonHeaders = { "Content-Type": "application/json" } as const;

function readCookie(name: string): string | undefined {
  if (typeof document === "undefined" || !document.cookie) return undefined;
  const prefix = `${name}=`;
  const part = document.cookie
    .split(";")
    .map((value) => value.trim())
    .find((value) => value.startsWith(prefix));
  if (!part) return undefined;
  const raw = part.slice(prefix.length);
  try {
    return decodeURIComponent(raw);
  } catch {
    // Browsers percent-encode cookie values; a malformed token is still better than none.
    return raw;
  }
}

/**
 * Headers for raw `fetch` mutations in the admin UI.
 *
 * Inertia's axios client adds these automatically; raw fetch does not. The
 * XSRF-TOKEN cookie is set by Laravel, and the framework expects it echoed in
 * the X-XSRF-TOKEN header (URL-decoded). Host apps that use cookie-based auth
 * must still enforce CSRF/same-origin checks server-side.
 */
export function xsrfHeaders(): Record<string, string> {
  const headers: Record<string, string> = { "X-Requested-With": "XMLHttpRequest" };
  const token = readCookie("XSRF-TOKEN");
  if (token) headers["X-XSRF-TOKEN"] = token;
  return headers;
}

/** JSON mutations: content type plus the XSRF/XHR headers. */
export function jsonMutationHeaders(): Record<string, string> {
  return { ...jsonHeaders, ...xsrfHeaders() };
}
