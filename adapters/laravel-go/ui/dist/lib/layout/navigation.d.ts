import type { NavigationConfig, NavigationGroup, NavigationItem } from "@quaestor/spec";
import { type UrlPolicy } from "@/lib/url";
declare const defaults: {
    readonly layout: "sidebar";
    readonly side: "left";
    readonly style: "classic";
    readonly tree: true;
    readonly collapsible: true;
};
export type NormalizedNavigationConfig = Required<NavigationConfig>;
export declare function normalizeNavigationConfig(config?: NavigationConfig): Required<NavigationConfig>;
/** Remove query + hash suffixes without changing the path itself. */
export declare function stripUrlSuffix(url: string): string;
/**
 * Navigation hrefs are app routes (relative) or explicit web/mail/tel targets.
 * Deliberately an allow-list: `javascript:`, `data:`, `vbscript:`, `file:`,
 * `blob:` and arbitrary app schemes are not navigation destinations. Raw
 * control bytes are rejected and every href must survive URL parsing.
 */
export declare const NAVIGATION_URL_POLICY: UrlPolicy;
/** Safe navigation href. Invalid runtime values fall back; dangerous schemes are rejected. */
export declare function safeLinkHref(value: unknown, fallback?: string): string;
/** True for relative/same-app hrefs that Inertia should handle; false for external URLs and non-http schemes. */
export declare function isInternalHref(value: unknown): boolean;
/** Validate image/asset URLs; reject markup, whitespace and unsafe schemes. */
export declare function safeAssetUrl(value: unknown, fallback?: string): string;
/** Exact current-page match. */
export declare function isCurrentPage(url: string, currentUrl?: string): boolean;
/** Exact current-page match or child-page match at a `/` boundary. */
export declare function isCurrent(url: string, currentUrl?: string): boolean;
export declare function canSeeNavigation(item: NavigationItem, permissions?: Set<string>): boolean;
export declare function itemContainsCurrent(item: NavigationItem, currentUrl?: string, permissions?: Set<string>, ancestors?: NavigationItem[]): boolean;
/** Every permission key the navigation tree declares, for when the host sends no granted set. */
export declare function declaredPermissions(groups: NavigationGroup[]): Set<string>;
export declare function filterNavigationGroups(groups: NavigationGroup[], permissions?: Set<string>): NavigationGroup[];
/** Stable, collision-resistant branch ID; labels are not identity. */
export declare function navigationItemId(item: NavigationItem, path: string): string;
export { defaults as navigationDefaults };
