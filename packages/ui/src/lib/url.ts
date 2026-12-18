/**
 * One URL sanitizer for every data-driven href. Call sites pass an explicit
 * policy so a list cell, a navigation link and an asset URL can share the
 * scheme/parsing rules without silently inheriting each other's.
 */

/** Schemes allowed for links rendered from schema/data. */
export const WEB_LINK_SCHEMES = ["http", "https", "mailto", "tel"] as const;

export interface UrlPolicy {
  /** Absolute schemes that are allowed. Relative (scheme-less) URLs are always allowed. */
  allow: readonly string[];
  /** Reject `//host` and `\\host` URLs that point at another origin. */
  rejectProtocolRelative?: boolean;
  /** Reject raw ASCII control characters anywhere in the URL. */
  rejectControlChars?: boolean;
  /** Require the URL to parse with the WHATWG URL parser. */
  requireParsable?: boolean;
  /** Base used to resolve relative URLs during the parsability check. */
  base?: string;
}

// Control characters are exactly what these guards must match.
// eslint-disable-next-line no-control-regex -- sanitizer intentionally matches ASCII control chars
const CONTROL_CHARS = /[\u0000-\u001f\u007f]/;
// Browsers ignore ASCII controls/whitespace inside a scheme, so probe a
// normalized copy: "java\tscript:" must be treated as javascript:.
// eslint-disable-next-line no-control-regex -- sanitizer intentionally matches ASCII control chars
const BROWSER_IGNORED = /[\u0000-\u0020\u007f-\u00a0]/g;
const SCHEME = /^([a-z][a-z0-9+.-]*):/;

/**
 * Return the trimmed URL when it satisfies the policy, else null.
 * Never rewrites the URL: callers get the original string or nothing.
 */
export function sanitizeUrl(raw: unknown, policy: UrlPolicy): string | null {
  if (typeof raw !== "string") return null;
  const trimmed = raw.trim();
  if (!trimmed) return null;
  if (policy.rejectControlChars && CONTROL_CHARS.test(trimmed)) return null;

  const probe = trimmed.replace(BROWSER_IGNORED, "").toLowerCase();
  if (!probe) return null;
  if (policy.rejectProtocolRelative && /^[\\/]{2}/.test(probe)) return null;

  const scheme = SCHEME.exec(probe)?.[1];
  if (scheme && !policy.allow.includes(scheme)) return null;

  if (policy.requireParsable) {
    try {
      // Relative admin paths resolve against the app origin instead of throwing.
      new URL(trimmed, policy.base ?? "http://quaestor.local");
    } catch {
      return null;
    }
  }
  return trimmed;
}
