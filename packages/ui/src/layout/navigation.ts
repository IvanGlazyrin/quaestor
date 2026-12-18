import type { NavigationConfig, NavigationGroup, NavigationItem } from "@quaestor/spec";
import { sanitizeUrl, WEB_LINK_SCHEMES, type UrlPolicy } from "@/lib/url";

const defaults = {
  layout: "sidebar",
  side: "left",
  style: "classic",
  tree: true,
  collapsible: true,
} as const satisfies Required<NavigationConfig>;

export type NormalizedNavigationConfig = Required<NavigationConfig>;

export function normalizeNavigationConfig(config?: NavigationConfig): Required<NavigationConfig> {
  const value = config ?? {};
  return {
    layout: value.layout === "top" ? "top" : "sidebar",
    side: value.side === "right" ? "right" : "left",
    style: value.style === "modern" || value.style === "compact" ? value.style : "classic",
    tree: typeof value.tree === "boolean" ? value.tree : true,
    collapsible: typeof value.collapsible === "boolean" ? value.collapsible : true,
  };
}

/** Remove query + hash suffixes without changing the path itself. */
export function stripUrlSuffix(url: string): string {
  if (typeof url !== "string") return "";
  return url.replace(/[?#].*$/, "");
}

function cleanPath(url: string | undefined): string {
  if (typeof url !== "string") return "";
  let value = stripUrlSuffix(url.trim());
  if (!value) return "";

  if (/^[a-zA-Z][a-zA-Z\d+.-]*:\/\//.test(value)) {
    try {
      value = new URL(value).pathname;
    } catch {
      return "";
    }
  } else if (value.startsWith("//")) {
    try {
      value = new URL(`http:${value}`).pathname;
    } catch {
      return "";
    }
  }

  // Query/hash may remain after origin extraction in exotic URLs; strip once more.
  value = stripUrlSuffix(value);
  if (value.length > 1 && value.endsWith("/")) value = value.slice(0, -1);
  return value || "/";
}

/**
 * Navigation hrefs are app routes (relative) or explicit web/mail/tel targets.
 * Deliberately an allow-list: `javascript:`, `data:`, `vbscript:`, `file:`,
 * `blob:` and arbitrary app schemes are not navigation destinations. Raw
 * control bytes are rejected and every href must survive URL parsing.
 */
export const NAVIGATION_URL_POLICY: UrlPolicy = {
  allow: WEB_LINK_SCHEMES,
  rejectProtocolRelative: true,
  rejectControlChars: true,
  requireParsable: true,
  base: "http://quaestor.local",
};

/** Safe navigation href. Invalid runtime values fall back; dangerous schemes are rejected. */
export function safeLinkHref(value: unknown, fallback = "/"): string {
  return sanitizeUrl(value, NAVIGATION_URL_POLICY) ?? fallback;
}

/** True for relative/same-app hrefs that Inertia should handle; false for external URLs and non-http schemes. */
export function isInternalHref(value: unknown): boolean {
  if (typeof value !== "string") return true;
  const href = value.trim();
  if (!href) return true;
  // WHATWG treats backslashes as slashes in special URLs: `\evil.com` and
  // `/\evil.com` resolve to `//evil.com`, so they must not be intercepted.
  const leading = href.match(/^[\\/]+/)?.[0] ?? "";
  if (leading.includes("\\") || leading.length >= 2) return false;
  if (leading === "/") return true;
  return !/^[a-zA-Z][a-zA-Z\d+.-]*:/.test(href);
}

/** Validate image/asset URLs; reject markup, whitespace and unsafe schemes. */
export function safeAssetUrl(value: unknown, fallback = ""): string {
  if (typeof value !== "string") return fallback;
  const trimmed = value.trim();
  if (!trimmed || /[\s<>"'`\\]/.test(trimmed)) return fallback;
  const href = safeLinkHref(trimmed, "");
  return href || fallback;
}

/** Exact current-page match. */
export function isCurrentPage(url: string, currentUrl?: string): boolean {
  if (!currentUrl) return false;
  const target = cleanPath(url);
  const current = cleanPath(currentUrl);
  return Boolean(target && current && current === target);
}

/** Exact current-page match or child-page match at a `/` boundary. */
export function isCurrent(url: string, currentUrl?: string): boolean {
  if (!currentUrl) return false;
  const target = cleanPath(url);
  const current = cleanPath(currentUrl);
  if (!target || !current) return false;
  if (current === target) return true;
  if (target === "/") return false; // root is not a global ancestor of every page
  return current.startsWith(`${target}/`);
}

/**
 * `permissions === undefined` means "no information" (show everything);
 * an empty set means "explicitly no permissions" (hide gated items).
 */
function permissionGranted(permission: string | undefined, permissions?: Set<string>): boolean {
  if (!permission) return true;
  if (!permissions) return true; // no info -> show
  return permissions.has(permission);
}

export function canSeeNavigation(item: NavigationItem, permissions?: Set<string>): boolean {
  if (!item) return false;
  if ((item as NavigationItem & { hidden?: boolean }).hidden === true) return false;
  return permissionGranted(item.permission, permissions);
}

export function itemContainsCurrent(
  item: NavigationItem,
  currentUrl?: string,
  permissions?: Set<string>,
  ancestors: NavigationItem[] = [],
): boolean {
  if (!item || !currentUrl || ancestors.includes(item)) return false;
  const currentOwnPage = canSeeNavigation(item, permissions) && isCurrent(item.url, currentUrl);
  if (currentOwnPage) return true;
  const nextAncestors = [...ancestors, item];
  return (Array.isArray(item.children) ? item.children : []).some(
    (child) => Boolean(child) && itemContainsCurrent(child, currentUrl, permissions, nextAncestors),
  );
}

/** Every permission key the navigation tree declares, for when the host sends no granted set. */
export function declaredPermissions(groups: NavigationGroup[]): Set<string> {
  const declared = new Set<string>();
  const visit = (items: NavigationItem[] | undefined) => {
    for (const item of Array.isArray(items) ? items : []) {
      if (!item || typeof item !== "object") continue;
      if (item.permission) declared.add(item.permission);
      visit(item.children);
    }
  };
  for (const group of Array.isArray(groups) ? groups : []) {
    if (group && typeof group === "object") visit(group.items);
  }
  return declared;
}

function filterNavigationItem(
  item: NavigationItem,
  permissions: Set<string> | undefined,
  ancestors: NavigationItem[] = [],
): NavigationItem | null {
  if (!item || typeof item !== "object") return null;
  if ((item as NavigationItem & { hidden?: boolean }).hidden === true) return null;
  if (ancestors.includes(item)) return null;

  const sourceChildren = Array.isArray(item.children) ? item.children : [];
  const children = sourceChildren
    .map((child) => filterNavigationItem(child, permissions, [...ancestors, item]))
    .filter((child): child is NavigationItem => child !== null);

  const canSee = canSeeNavigation(item, permissions);
  if (!canSee && children.length === 0) return null;

  const output: NavigationItem = { ...item };
  if (item.children !== undefined) output.children = children;
  return output;
}

export function filterNavigationGroups(groups: NavigationGroup[], permissions?: Set<string>): NavigationGroup[] {
  const sourceGroups = Array.isArray(groups) ? groups : [];
  const output: NavigationGroup[] = [];
  for (const group of sourceGroups) {
    if (!group || typeof group !== "object") continue;
    const sourceItems = Array.isArray(group.items) ? group.items : [];
    const items = sourceItems
      .map((item) => filterNavigationItem(item, permissions))
      .filter((item): item is NavigationItem => item !== null);
    if (items.length === 0) continue; // Empty groups are removed; empty navigation itself remains safe.
    output.push({ ...group, items });
  }
  return output;
}

function safeId(value: unknown): string {
  const cleaned = String(value ?? "")
    .replace(/[^a-zA-Z0-9_-]+/g, "-")
    .replace(/^-+|-+$/g, "");
  return cleaned || "item";
}

/** Stable, collision-resistant branch ID; labels are not identity. */
export function navigationItemId(item: NavigationItem, path: string): string {
  return `nav-${safeId(item.url)}-${safeId(item.label)}-${safeId(item.resource)}-${safeId(path)}`;
}

export { defaults as navigationDefaults };
