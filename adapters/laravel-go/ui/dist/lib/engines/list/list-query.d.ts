/**
 * Build Inertia query params for server-side list operations.
 * Pure; no backend coupling. Backend re-whitelists everything.
 */
import type { ListQuery, SortDir } from "@quaestor/spec";
export declare function buildListParams(query: ListQuery): Record<string, string>;
export declare function toggleSort(current: {
    sort?: string;
    dir?: SortDir;
}, field: string): {
    sort: string;
    dir: SortDir;
};
/** Append params to a URL preserving existing query string. */
export declare function withParams(url: string, params: Record<string, string>): string;
