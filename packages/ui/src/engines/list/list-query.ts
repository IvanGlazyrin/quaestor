/**
 * Build Inertia query params for server-side list operations.
 * Pure; no backend coupling. Backend re-whitelists everything.
 */
import type { ListQuery, SortDir } from "@quaestor/spec";

export function buildListParams(query: ListQuery): Record<string, string> {
  const params: Record<string, string> = {
    page: String(query.page || 1),
    perPage: String(query.perPage || 15),
  };
  if (query.sort) params.sort = query.sort;
  if (query.dir) params.dir = query.dir;
  if (query.search) params.search = query.search;
  for (const [k, v] of Object.entries(query.filters ?? {})) {
    if (v == null || v === "" || v === false) continue;
    if (Array.isArray(v)) {
      if (v.length) params[`filters[${k}]`] = v.map(String).join(",");
    } else if (v === true) {
      params[`filters[${k}]`] = "1";
    } else if (typeof v === "object") {
      const range = v as { from?: unknown; to?: unknown };
      const from = range.from == null ? "" : String(range.from);
      const to = range.to == null ? "" : String(range.to);
      if (from || to) params[`filters[${k}]`] = `${from}|${to}`;
    } else {
      params[`filters[${k}]`] = String(v);
    }
  }
  return params;
}

export function toggleSort(current: { sort?: string; dir?: SortDir }, field: string): { sort: string; dir: SortDir } {
  if (current.sort === field) {
    return { sort: field, dir: current.dir === "asc" ? "desc" : "asc" };
  }
  return { sort: field, dir: "asc" };
}

/** Append params to a URL preserving existing query string. */
export function withParams(url: string, params: Record<string, string>): string {
  const [base, existing] = url.split("?");
  const search = new URLSearchParams(existing ?? "");
  for (const [k, v] of Object.entries(params)) search.set(k, v);
  const qs = search.toString();
  return qs ? `${base}?${qs}` : base;
}
