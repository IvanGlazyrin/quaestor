import type { ListQuery } from "@quaestor/spec";
export type OnNavigate = (url: string) => void;
export declare function navigateTo(url: string, mock?: boolean, onNavigate?: OnNavigate): void;
export declare function makeNavigate(baseUrl: string, mock?: boolean, onNavigate?: OnNavigate): (nextQuery: ListQuery) => void;
export declare function bulkDeleteUrl(baseUrl: string, ids: Array<string | number>, mock?: boolean): void;
