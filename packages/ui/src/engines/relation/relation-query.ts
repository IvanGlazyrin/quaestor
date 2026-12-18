/**
 * Query controls accepted by the relation endpoints (relation_controller.go:
 * perPage/page/q). The response shape is unchanged: one page of attached and
 * available rows, so "has next" is inferred from a full page.
 */

export interface RelationQuery {
  page: number;
  perPage: number;
  /** Available-list search; the adapter ignores it for attached rows. */
  q?: string;
}

/** Server default for relation pages (defaultRelationLimit); the adapter caps perPage at 200. */
export const DEFAULT_RELATION_PER_PAGE = 50;

/** Server cap on a relation page size (perPage is capped again by the repository). */
export const MAX_RELATION_PER_PAGE = 200;

/**
 * Clamp a requested page size to what the adapter can actually return. Every
 * consumer (URL params, full-page detection) must use the same value: asking
 * for 500 while the server returns at most 200 would make a full page look
 * short and hide the next page forever.
 */
export function clampRelationPerPage(perPage?: number): number {
  if (perPage == null || !Number.isFinite(perPage) || perPage < 1) return DEFAULT_RELATION_PER_PAGE;
  return Math.min(Math.floor(perPage), MAX_RELATION_PER_PAGE);
}

/** `page`/`perPage` always, `q` only when non-empty (the adapter trims it anyway). */
export function relationQueryParams(query?: Partial<RelationQuery>): URLSearchParams {
  const params = new URLSearchParams();
  if (!query) return params;
  if (query.page != null) params.set("page", String(query.page));
  if (query.perPage != null) params.set("perPage", String(clampRelationPerPage(query.perPage)));
  const q = query.q?.trim();
  if (q) params.set("q", q);
  return params;
}

/** Append the relation query to a URL, keeping any existing query string and hash. */
export function relationQueryUrl(url: string, query?: Partial<RelationQuery>): string {
  const qs = relationQueryParams(query).toString();
  if (!qs) return url;
  const hashAt = url.indexOf("#");
  const base = hashAt === -1 ? url : url.slice(0, hashAt);
  const hash = hashAt === -1 ? "" : url.slice(hashAt);
  const sep = base.includes("?") ? "&" : "?";
  return `${base}${sep}${qs}${hash}`;
}

/**
 * Whether a page can have a successor. The endpoint returns no total, so a
 * full page (len == effective perPage) is the only signal that more rows may
 * exist. The requested size is clamped first: the server never returns more
 * than its cap, so a capped page is still "full".
 */
export function hasNextRelationPage(rows: unknown[] | undefined, perPage: number): boolean {
  return (rows?.length ?? 0) >= clampRelationPerPage(perPage);
}
