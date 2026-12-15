import type { ListQuery } from "@quaestor/spec";
export type OnNavigate = (url: string) => void;
export declare function navigateTo(url: string, mock?: boolean, onNavigate?: OnNavigate): void;
export declare function makeNavigate(baseUrl: string, mock?: boolean, onNavigate?: OnNavigate): (nextQuery: ListQuery) => void;
/**
 * Bulk-delete visit as a promise: resolves once the server accepted the
 * request; rejects on validation errors, network/HTTP failures or cancellation.
 * Callers can keep the confirm dialog open and the selection intact until it
 * resolves.
 */
export declare function bulkDeleteUrl(baseUrl: string, ids: Array<string | number>, mock?: boolean): Promise<void>;
