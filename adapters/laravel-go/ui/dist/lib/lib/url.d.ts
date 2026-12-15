/**
 * One URL sanitizer for every data-driven href. Call sites pass an explicit
 * policy so a list cell, a navigation link and an asset URL can share the
 * scheme/parsing rules without silently inheriting each other's.
 */
/** Schemes allowed for links rendered from schema/data. */
export declare const WEB_LINK_SCHEMES: readonly ["http", "https", "mailto", "tel"];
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
/**
 * Return the trimmed URL when it satisfies the policy, else null.
 * Never rewrites the URL: callers get the original string or nothing.
 */
export declare function sanitizeUrl(raw: unknown, policy: UrlPolicy): string | null;
