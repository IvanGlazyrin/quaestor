/** Inertia navigation for lists (SOLID: separated). */
import { router } from "@inertiajs/react";
import { buildListParams, withParams } from "./list-query";
import type { ListQuery } from "@quaestor/spec";

export type OnNavigate = (url: string) => void;

export function navigateTo(url: string, mock?: boolean, onNavigate?: OnNavigate): void {
  if (onNavigate) onNavigate(url);
  else if (!mock) router.visit(url);
  else window.location.href = url;
}

export function makeNavigate(baseUrl: string, mock?: boolean, onNavigate?: OnNavigate) {
  return (nextQuery: ListQuery): void => {
    const url = withParams(baseUrl, buildListParams(nextQuery));
    if (onNavigate) onNavigate(url);
    else if (!mock) router.visit(url, { preserveState: true, preserveScroll: true, replace: true });
  };
}

export function bulkDeleteUrl(baseUrl: string, ids: Array<string | number>, mock?: boolean): void {
  if (!mock) {
    router.post(`${baseUrl}/bulk-delete`, { ids }, { preserveState: true });
  }
}
