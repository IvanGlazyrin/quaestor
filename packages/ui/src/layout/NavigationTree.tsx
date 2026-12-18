import type { ComponentType, ReactNode } from "react";
import { Link } from "@inertiajs/react";
import { ChevronRight, icons, type LucideProps } from "lucide-react";
import type { NavigationItem } from "@quaestor/spec";
import { cn } from "@/lib/utils";
import { useT, type TFunction } from "@/lib/i18n";
import {
  canSeeNavigation,
  filterNavigationGroups,
  isCurrentPage,
  isInternalHref,
  itemContainsCurrent,
  navigationItemId,
  safeAssetUrl,
  safeLinkHref,
} from "./navigation";

const lucideIcons = icons as unknown as Record<string, ComponentType<LucideProps>>;

/** Common legacy Lucide aliases + renamed exports. */
const iconAliases: Record<string, string> = {
  "check-square": "SquareCheck",
  CheckSquare: "SquareCheck",
  "square-check": "SquareCheck",
};

export interface NavigationTreeProps {
  items: NavigationItem[];
  currentUrl?: string;
  permissions?: Set<string>;
  /** Render nested children; default true. */
  tree?: boolean;
  /** Branch expand/collapse; default true. */
  collapsible?: boolean;
  depth?: number;
  expanded: Set<string>;
  onToggle: (id: string, open: boolean) => void;
  onNavigate?: () => void;
  /** Renderer-only path prefix used for stable unique IDs + React keys. */
  pathPrefix?: string;
}

export function NavigationIcon({
  name,
  url,
  className,
}: {
  name?: string;
  url?: string;
  className?: string;
}) {
  const imageUrl = safeAssetUrl(url);
  if (imageUrl) {
    return (
      <img
        src={imageUrl}
        alt=""
        aria-hidden="true"
        className={cn("size-4 shrink-0", className)}
      />
    );
  }
  if (typeof name !== "string" || !name) return null;
  const pascalName = pascalCase(name);
  const IconComponent =
    lucideIcons[pascalName] ?? lucideIcons[iconAliases[name] ?? iconAliases[pascalName] ?? pascalName];
  return IconComponent ? (
    <IconComponent className={cn("size-4 shrink-0 text-muted-foreground", className)} aria-hidden="true" />
  ) : null;
}

/** Inertia link for app routes; plain anchor for external URLs and non-http schemes. */
export function NavigationLink({
  href,
  className,
  ariaCurrent,
  onNavigate,
  children,
}: {
  href: unknown;
  className?: string;
  ariaCurrent?: "page";
  onNavigate?: () => void;
  children: ReactNode;
}) {
  const safeHref = safeLinkHref(href, "/");
  if (!isInternalHref(safeHref)) {
    return (
      <a
        href={safeHref}
        className={className}
        aria-current={ariaCurrent}
        rel="noopener noreferrer"
        onClick={onNavigate}
      >
        {children}
      </a>
    );
  }
  return (
    <Link href={safeHref} className={className} aria-current={ariaCurrent} onClick={onNavigate}>
      {children}
    </Link>
  );
}

/** Coerce runtime label values to a safe React text child. */
export function navigationLabel(value: unknown): string {
  if (typeof value === "string") return value;
  if (value == null) return "";
  return String(value);
}

export function NavigationTree(props: NavigationTreeProps) {
  const {
    items,
    currentUrl,
    permissions = new Set<string>(),
    tree,
    collapsible,
    depth = 0,
    expanded,
    onToggle,
    onNavigate,
    pathPrefix = "0",
  } = props;
  const t = useT();

  // Permissions are applied once at the tree boundary (AppLayout has already
  // filtered the app navigation; standalone trees get the same guarantees).
  // Everything passed down from here is already clean, so rendering never
  // re-filters a subtree: O(n) instead of O(n * depth).
  const visibleItems = permittedItems(items, permissions);

  const renderedItems = renderItems(visibleItems, {
    currentUrl,
    permissions,
    tree: typeof tree === "boolean" ? tree : true,
    collapsible: typeof collapsible === "boolean" ? collapsible : true,
    expanded: expanded ?? new Set<string>(),
    onToggle,
    onNavigate,
    depth,
    pathPrefix,
    t,
  });

  return <ul className={cn("quaestor-navigation-tree", depth > 0 && "navigation-children")}>{renderedItems}</ul>;
}

interface RenderOptions {
  currentUrl?: string;
  permissions: Set<string>;
  tree: boolean;
  collapsible: boolean;
  expanded: Set<string>;
  onToggle: (id: string, open: boolean) => void;
  onNavigate?: () => void;
  depth: number;
  pathPrefix: string;
  t: TFunction;
}

function permittedItems(items: NavigationItem[] | undefined, permissions: Set<string>): NavigationItem[] {
  if (!Array.isArray(items)) return [];
  return filterNavigationGroups([{ label: "", items }], permissions)[0]?.items ?? [];
}

/** Render already-permitted items; recursion carries the clean children down. */
function renderItems(items: NavigationItem[] | undefined, options: RenderOptions, ancestors: NavigationItem[] = []): ReactNode[] {
  return (Array.isArray(items) ? items : [])
    .map((item, index) => renderItem(item, index, options, ancestors))
    .filter(Boolean);
}

/** Strip the rendering surface from a branch path so expansion is shared across surfaces. */
function logicalBranchPath(path: string): string {
  return path.replace(/^(?:desktop|mobile|top)\./, "");
}

function renderItem(item: NavigationItem, index: number, options: RenderOptions, ancestors: NavigationItem[]): ReactNode {
  if (!item || typeof item !== "object" || ancestors.includes(item)) return null;
  if ((item as NavigationItem & { hidden?: boolean }).hidden === true) return null;

  const itemPath = `${options.pathPrefix}.${index}`;
  // Expansion is logical (shared across desktop/mobile/top); DOM IDs stay unique per surface.
  const id = navigationItemId(item, logicalBranchPath(itemPath));
  const domId = navigationItemId(item, itemPath);
  const childrenId = `${domId}-children`;
  const sourceChildren = Array.isArray(item.children) ? item.children : [];
  const hasChildren = options.tree && sourceChildren.length > 0;
  const open = !options.collapsible || options.expanded.has(id);
  const current = canSeeNavigation(item, options.permissions) && isCurrentPage(item.url, options.currentUrl);
  const activeBranch = itemContainsCurrent(item, options.currentUrl, options.permissions);
  const canRenderLink = canSeeNavigation(item, options.permissions);
  const label = navigationLabel(item.label);
  const key = `${item.url ?? ""}|${label}|${item.resource ?? ""}|${index}|${itemPath}`;

  const renderedChildren =
    hasChildren && open
      ? renderItems(
          sourceChildren,
          { ...options, depth: options.depth + 1, pathPrefix: itemPath },
          [...ancestors, item],
        )
      : [];

  return (
    <li key={key} className={cn("navigation-item", activeBranch && "has-active")} data-depth={options.depth}>
      <div className={cn("navigation-row", current && "is-current", activeBranch && "has-active")}>
        {canRenderLink ? (
          <NavigationLink
            href={item.url}
            ariaCurrent={current ? "page" : undefined}
            className={cn("navigation-link", current && "is-current", activeBranch && "has-active")}
            onNavigate={options.onNavigate}
          >
            <NavigationIcon name={item.icon} url={item.iconUrl} />
            <span className="navigation-label truncate">{label}</span>
          </NavigationLink>
        ) : (
          <span className="navigation-link navigation-label truncate">
            <NavigationIcon name={item.icon} url={item.iconUrl} />
            <span className="navigation-label truncate">{label}</span>
          </span>
        )}
        {hasChildren && options.collapsible && (
          <button
            type="button"
            className={cn("navigation-toggle", open && "is-open")}
            aria-expanded={open}
            aria-controls={open ? childrenId : undefined}
            aria-label={(open ? options.t("nav.collapse", { label }) : options.t("nav.expand", { label })).trim()}
            onClick={() => options.onToggle(id, !open)}
          >
            <ChevronRight className="size-4" aria-hidden="true" />
          </button>
        )}
      </div>
      {hasChildren && open && (
        <ul id={childrenId} className="navigation-children">
          {renderedChildren}
        </ul>
      )}
    </li>
  );
}

/** Render a Lucide icon by name (kebab/snake/camel -> PascalCase). */
export function pascalCase(value: string): string {
  return value
    .replace(/[^a-zA-Z0-9]+/g, " ")
    .split(" ")
    .filter(Boolean)
    .map((word) => word.charAt(0).toUpperCase() + word.slice(1))
    .join("");
}
