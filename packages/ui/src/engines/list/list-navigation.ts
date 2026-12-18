/** Inertia navigation for lists (SOLID: separated). */
import { router } from "@inertiajs/react";
import { buildListParams, withParams } from "./list-query";
import type { ListQuery } from "@quaestor/spec";

export type OnNavigate = (url: string) => void;

export function navigateTo(url: string, mock?: boolean, onNavigate?: OnNavigate): void {
  if (onNavigate) onNavigate(url);
  // Previews (Builder, docs) must survive a click: show the target in a new tab
  // instead of replacing the host page.
  else if (mock) window.open(url, "_blank", "noopener,noreferrer");
  else router.visit(url);
}

export function makeNavigate(baseUrl: string, mock?: boolean, onNavigate?: OnNavigate) {
  return (nextQuery: ListQuery): void => {
    const url = withParams(baseUrl, buildListParams(nextQuery));
    if (onNavigate) onNavigate(url);
    else if (!mock) router.visit(url, { preserveState: true, preserveScroll: true, replace: true });
  };
}

/**
 * Bulk-delete visit as a promise: resolves once the server accepted the
 * request; rejects on validation errors, network/HTTP failures or cancellation.
 * Callers can keep the confirm dialog open and the selection intact until it
 * resolves.
 */
export function bulkDeleteUrl(baseUrl: string, ids: Array<string | number>, mock?: boolean): Promise<void> {
  if (mock) return Promise.resolve();
  return new Promise<void>((resolve, reject) => {
    let settled = false;
    const succeed = () => {
      if (settled) return;
      settled = true;
      resolve();
    };
    const fail = (errors?: Record<string, string>) => {
      if (settled) return;
      settled = true;
      const message = errors ? Object.values(errors)[0] : undefined;
      reject(new Error(message || "Bulk delete failed"));
    };
    router.post(
      `${baseUrl}/bulk-delete`,
      { ids },
      {
        preserveState: true,
        onSuccess: succeed,
        onError: fail,
        // Cancelled visits and network/HTTP failures never reach onError.
        onFinish: () => fail(),
      },
    );
  });
}
