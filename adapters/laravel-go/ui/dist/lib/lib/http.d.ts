/** Shared JSON request headers for fetch-based admin calls. */
export declare const jsonHeaders: {
    readonly "Content-Type": "application/json";
};
/**
 * Headers for raw `fetch` mutations in the admin UI.
 *
 * Inertia's axios client adds these automatically; raw fetch does not. The
 * XSRF-TOKEN cookie is set by Laravel, and the framework expects it echoed in
 * the X-XSRF-TOKEN header (URL-decoded). Host apps that use cookie-based auth
 * must still enforce CSRF/same-origin checks server-side.
 */
export declare function xsrfHeaders(): Record<string, string>;
/** JSON mutations: content type plus the XSRF/XHR headers. */
export declare function jsonMutationHeaders(): Record<string, string>;
