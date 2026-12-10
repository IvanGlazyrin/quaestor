/** AppLayout — configurable navigation + breadcrumbs + notifications (Sonner) + theme toggle. */
import { useEffect, useRef, useState, type ReactNode } from "react";
import { Sun, Moon, Menu, Monitor, ChevronDown } from "lucide-react";
import { toast } from "sonner";
import { Toaster } from "@/components/ui/sonner";
import { Button } from "@/components/ui/button";
import { Separator } from "@/components/ui/separator";
import { ScrollArea } from "@/components/ui/scroll-area";
import { TooltipProvider } from "@/components/ui/tooltip";
import { Sheet, SheetContent, SheetDescription, SheetTitle, SheetTrigger } from "@/components/ui/sheet";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import {
  Breadcrumb,
  BreadcrumbItem,
  BreadcrumbLink,
  BreadcrumbList,
  BreadcrumbPage,
  BreadcrumbSeparator,
} from "@/components/ui/breadcrumb";
import { ThemeProvider, useTheme, type Theme } from "./theme";
import { cn } from "@/lib/utils";
import { I18nProvider, useT } from "@/lib/i18n";
import type {
  Breadcrumb as Crumb,
  NavigationBranding,
  NavigationConfig,
  NavigationGroup,
  NavigationItem,
  NavigationSide,
  SharedProps,
} from "@quaestor/spec";
import { NavigationBranding as NavigationBrandingView } from "./NavigationBranding";
import { NavigationIcon, NavigationLink, NavigationTree, navigationLabel } from "./NavigationTree";
import {
  canSeeNavigation,
  filterNavigationGroups,
  isCurrentPage,
  itemContainsCurrent,
  navigationItemId,
  normalizeNavigationConfig,
  safeLinkHref,
} from "./navigation";

export interface AppLayoutProps {
  children: ReactNode;
  /** Navigation groups; recursive `NavigationItem.children` are supported. */
  navigation?: NavigationGroup[];
  /** App title. */
  title?: string;
  /** Breadcrumb trail. */
  breadcrumbs?: Crumb[];
  /** Currently active URL. */
  currentUrl?: string;
  /** Permissions held by the user; items without permission are shown. */
  permissions?: string[];
  /** Flash messages delivered by backend Inertia shared props. */
  flash?: SharedProps["flash"];
  /** Sidebar footer. */
  sidebarFooter?: ReactNode;
  /** Navigation layout, hierarchy and visual preset. */
  navigationConfig?: NavigationConfig;
  /** Application branding shown in navigation. */
  branding?: NavigationBranding;
  /** UI locale (default `ru`). */
  locale?: string;
  /** Flat translation overrides merged over the built-in dictionary. */
  translations?: Record<string, string>;
}

function nonBlank(value: unknown): value is string {
  return typeof value === "string" && value.trim().length > 0;
}

export function AppLayout(props: AppLayoutProps) {
  return (
    <I18nProvider locale={props.locale} translations={props.translations}>
      <ThemeProvider>
        <TooltipProvider>
          <AppLayoutInner {...props} />
          <Toaster richColors position="top-right" />
        </TooltipProvider>
      </ThemeProvider>
    </I18nProvider>
  );
}

function AppLayoutInner({
  children,
  navigation = [],
  title = "Quaestor",
  breadcrumbs = [],
  currentUrl,
  permissions,
  flash,
  sidebarFooter,
  navigationConfig,
  branding,
}: AppLayoutProps) {
  const { theme, setTheme } = useTheme();
  const t = useT();
  const perms = new Set(Array.isArray(permissions) ? permissions : []);
  const config = normalizeNavigationConfig(navigationConfig);
  const filteredNavigation = filterNavigationGroups(Array.isArray(navigation) ? navigation : [], perms);
  const callerTitle = nonBlank(title) ? title : "Quaestor";
  const safeTitle = typeof branding?.title === "string" && branding.title.trim() ? branding.title : callerTitle;
  const lastFlash = useRef<string>("");
  const [expanded, setExpanded] = useState<Set<string>>(new Set());
  const [mobileOpen, setMobileOpen] = useState(false);
  const storageKey = `quaestor-navigation-expanded:${safeTitle}`;

  useEffect(() => {
    if (!flash) return;
    const key = JSON.stringify(flash);
    if (key === "{}" || key === lastFlash.current) return;
    lastFlash.current = key;
    if (flash.success) toast.success(flash.success);
    if (flash.error) toast.error(flash.error);
    if (flash.info) toast.info(flash.info);
    if (flash.warning) toast.warning(flash.warning);
  }, [flash]);

  // Hydrate persisted expansion + active ancestors after mounting (SSR safe).
  useEffect(() => {
    if (!config.collapsible || !config.tree) return;
    let saved: string[] = [];
    try {
      const raw = window.localStorage.getItem(storageKey);
      const parsed = raw ? (JSON.parse(raw) as unknown) : [];
      if (Array.isArray(parsed)) saved = parsed.filter((value): value is string => typeof value === "string");
    } catch {
      saved = [];
    }
    const active = collectActiveBranchIds(filteredNavigation, currentUrl, perms, config.tree);
    setExpanded((previous) => new Set([...saved, ...previous, ...active]));
    // Mount restoration; current-URL changes are handled separately and never remove user choices.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  // Entering an active route expands permitted ancestors but does not collapse anything.
  useEffect(() => {
    if (!config.collapsible || !config.tree) return;
    const active = collectActiveBranchIds(filteredNavigation, currentUrl, perms, config.tree);
    if (active.length === 0) return;
    setExpanded((previous) => {
      let changed = false;
      const next = new Set(previous);
      for (const id of active) {
        if (!next.has(id)) {
          next.add(id);
          changed = true;
        }
      }
      return changed ? next : previous;
    });
    // Current-URL transitions expand; permission/navigation renders alone never reopen explicitly collapsed branches.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [currentUrl]);

  // Persist explicit + automatic expansion; never fail in private mode or SSR.
  useEffect(() => {
    if (!config.collapsible || !config.tree) return;
    try {
      window.localStorage.setItem(storageKey, JSON.stringify([...expanded].sort()));
    } catch {
      // Storage is an enhancement, not a navigation requirement.
    }
  }, [config.collapsible, config.tree, expanded, storageKey]);

  function toggleBranch(id: string, open: boolean) {
    setExpanded((previous) => {
      const next = new Set(previous);
      if (open) next.add(id);
      else next.delete(id);
      return next;
    });
  }

  const navigationProps = {
    currentUrl,
    permissions: perms,
    tree: config.tree,
    collapsible: config.collapsible,
    expanded,
    onToggle: toggleBranch,
  };

  const brandingView = <NavigationBrandingView branding={branding} title={safeTitle} />;
  const hasNavigation = filteredNavigation.length > 0;
  const mobileNavigation = !hasNavigation ? null : (
    <MobileNavigation
      open={mobileOpen}
      onOpenChange={setMobileOpen}
      side={config.side}
      branding={branding}
      title={safeTitle}
      groups={filteredNavigation}
      namespace="mobile"
      navigationProps={navigationProps}
      onNavigate={() => setMobileOpen(false)}
      sidebarFooter={sidebarFooter}
    />
  );

  const breadcrumb = (
    <Breadcrumb>
      <BreadcrumbList>
        {breadcrumbs.map((b, i) => (
          <span key={i} className="contents">
            {i > 0 && <BreadcrumbSeparator />}
            <BreadcrumbItem>
              {b.url && i < breadcrumbs.length - 1 ? (
                <BreadcrumbLink href={safeLinkHref(b.url, "/")}>{b.label}</BreadcrumbLink>
              ) : (
                <BreadcrumbPage>{b.label}</BreadcrumbPage>
              )}
            </BreadcrumbItem>
          </span>
        ))}
      </BreadcrumbList>
    </Breadcrumb>
  );
  const themeToggle = <ThemeToggle theme={theme} setTheme={setTheme} />;

  return (
    <div
      className={cn("quaestor-shell quaestor-admin flex min-h-screen bg-background text-foreground", config.layout === "top" && "flex-col")}
      data-navigation-layout={config.layout}
      data-navigation-side={config.side}
      data-navigation-style={config.style}
      data-navigation-tree={config.tree}
      data-navigation-collapsible={config.collapsible}
    >
      {config.layout === "top" ? (
        <TopNavigation
          branding={branding}
          title={safeTitle}
          groups={filteredNavigation}
          navigationProps={navigationProps}
          mobileNavigation={mobileNavigation}
          onNavigate={() => setMobileOpen(false)}
          sidebarFooter={sidebarFooter}
        />
      ) : (
        /* Sidebar */
        <aside
          className={cn(
            "hidden w-[var(--quaestor-sidebar-width,16rem)] shrink-0 bg-sidebar text-sidebar-foreground md:sticky md:top-0 md:block md:h-dvh md:overflow-hidden",
            config.side === "right" ? "border-l md:order-last" : "border-r",
          )}
        >
          <SidebarContent
            branding={brandingView}
            groups={filteredNavigation}
            namespace="desktop"
            navigationProps={navigationProps}
            onNavigate={() => setMobileOpen(false)}
            sidebarFooter={sidebarFooter}
          />
        </aside>
      )}

      {/* Main */}
      <div className="flex min-w-0 flex-1 flex-col">
        <div className="flex h-14 items-center justify-between border-b px-4 md:px-6">
          <div className="flex min-w-0 items-center gap-2">
            {config.layout === "sidebar" && mobileNavigation}
            {config.layout === "sidebar" && (hasNavigation || branding) && <div className="md:hidden">{brandingView}</div>}
            {breadcrumb}
          </div>
          {themeToggle}
        </div>
        <main className="flex-1 p-4 md:p-6">{children}</main>
      </div>
    </div>
  );
}

function TopNavigation({
  branding,
  title,
  groups,
  navigationProps,
  mobileNavigation,
  onNavigate,
  sidebarFooter,
}: {
  branding?: NavigationBranding;
  title: string;
  groups: NavigationGroup[];
  navigationProps: NavigationRenderingProps;
  mobileNavigation: ReactNode;
  onNavigate?: () => void;
  sidebarFooter?: ReactNode;
}) {
  const t = useT();
  return (
    <header className="quaestor-top sticky top-0 z-40 flex h-16 items-center gap-4 border-b bg-background/95 px-4 backdrop-blur md:px-6">
      <NavigationBrandingView branding={branding} title={title} />
      <nav className="quaestor-top-nav hidden min-w-0 flex-1 items-center justify-start gap-1 overflow-x-auto md:flex" aria-label="Primary navigation">
        {groups.map((group, groupIndex) =>
          group.items?.length ? (
            <TopNavigationGroup
              key={`${group.label ?? ""}|${groupIndex}`}
              group={group}
              groupIndex={groupIndex}
              navigationProps={navigationProps}
              onNavigate={onNavigate}
            />
          ) : null,
        )}
        {groups.length === 0 && <span className="px-2 text-sm text-muted-foreground">{t("nav.noResources")}</span>}
      </nav>
      <div className="ml-auto flex items-center gap-1">
        {sidebarFooter && <div className="hidden md:block">{sidebarFooter}</div>}
        {mobileNavigation}
      </div>
    </header>
  );
}

function TopNavigationGroup({
  group,
  groupIndex,
  navigationProps,
  onNavigate,
}: {
  group: NavigationGroup;
  groupIndex: number;
  navigationProps: NavigationRenderingProps;
  onNavigate?: () => void;
}) {
  const [open, setOpen] = useState(false);
  const items = group.items ?? [];
  const active = items.some((item) => itemContainsCurrent(item, navigationProps.currentUrl, navigationProps.permissions));
  const onlyItem = items[0];
  const groupLabel = navigationLabel(group.label);
  const onlyItemLabel = navigationLabel(onlyItem?.label);
  const hasGroupContent = Boolean(groupLabel || group.icon || group.iconUrl);
  const navigate = () => {
    setOpen(false);
    onNavigate?.();
  };

  if (
    items.length === 1 &&
    onlyItem &&
    canSeeNavigation(onlyItem, navigationProps.permissions) &&
    !hasGroupContent &&
    (!navigationProps.tree || !onlyItem.children?.length)
  ) {
    const current = isCurrentPage(onlyItem.url, navigationProps.currentUrl);
    return (
      <NavigationLink
        href={onlyItem.url}
        onNavigate={navigate}
        className={cn(
          "flex h-10 items-center gap-2 rounded-md px-3 text-sm font-medium transition-colors hover:bg-accent hover:text-accent-foreground focus-visible:outline-none focus-visible:ring-3 focus-visible:ring-ring/50",
          active && "bg-accent text-accent-foreground",
          current && "is-current",
        )}
        ariaCurrent={current ? "page" : undefined}
      >
        {(onlyItem.icon || onlyItem.iconUrl) && <NavigationIcon name={onlyItem.icon} url={onlyItem.iconUrl} className="navigation-group-icon" />}
        <span className="max-w-36 truncate">{onlyItemLabel}</span>
      </NavigationLink>
    );
  }

  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <button
          type="button"
          className={cn(
            "navigation-top-group flex h-10 items-center gap-2 rounded-md px-3 text-sm font-medium transition-colors hover:bg-accent hover:text-accent-foreground focus-visible:outline-none focus-visible:ring-3 focus-visible:ring-ring/50",
            active && "bg-accent text-accent-foreground",
          )}
          aria-label={groupLabel || undefined}
        >
          {(group.icon || group.iconUrl) && <NavigationIcon name={group.icon} url={group.iconUrl} className="navigation-group-icon" />}
          <span className="max-w-36 truncate">{groupLabel || onlyItemLabel}</span>
          <ChevronDown className="size-3.5 opacity-60" aria-hidden="true" />
        </button>
      </PopoverTrigger>
      <PopoverContent
        align="start"
        aria-label={group.label || "Navigation group"}
        className="quaestor-top-popover max-h-[var(--radix-popover-content-available-height)] w-72 overflow-y-auto p-2"
      >
        <NavigationTree
          items={items}
          currentUrl={navigationProps.currentUrl}
          permissions={navigationProps.permissions}
          tree={navigationProps.tree}
          collapsible={navigationProps.collapsible}
          expanded={navigationProps.expanded}
          onToggle={navigationProps.onToggle}
          onNavigate={navigate}
          pathPrefix={`top.${groupIndex}`}
        />
      </PopoverContent>
    </Popover>
  );
}

interface NavigationRenderingProps {
  currentUrl?: string;
  permissions: Set<string>;
  tree: boolean;
  collapsible: boolean;
  expanded: Set<string>;
  onToggle: (id: string, open: boolean) => void;
}

function SidebarContent({
  branding,
  groups,
  namespace,
  navigationProps,
  onNavigate,
  sidebarFooter,
}: {
  branding: ReactNode;
  groups: NavigationGroup[];
  namespace: string;
  navigationProps: NavigationRenderingProps;
  onNavigate?: () => void;
  sidebarFooter?: ReactNode;
}) {
  const t = useT();
  return (
    <div className="quaestor-sidebar-inner flex h-full min-h-0 flex-col">
      <div className="quaestor-branding border-b px-4 py-3">{branding}</div>
      <ScrollArea className="quaestor-sidebar-scroll min-h-0 flex-1">
        <nav className="quaestor-navigation p-3" aria-label="Primary navigation">
          <NavigationGroups groups={groups} namespace={namespace} navigationProps={navigationProps} onNavigate={onNavigate} />
          {groups.length === 0 && <p className="px-2 text-sm text-muted-foreground">{t("nav.noResources")}</p>}
        </nav>
      </ScrollArea>
      {sidebarFooter && <div className="quaestor-sidebar-footer border-t p-3">{sidebarFooter}</div>}
    </div>
  );
}

function NavigationGroups({
  groups,
  namespace,
  navigationProps,
  onNavigate,
}: {
  groups: NavigationGroup[];
  namespace: string;
  navigationProps: NavigationRenderingProps;
  onNavigate?: () => void;
}) {
  return (
    <div className="quaestor-navigation-groups space-y-4">
      {groups.map((group, groupIndex) => {
        const groupLabel = navigationLabel(group.label);
        return (
          <section className="navigation-group" key={`${groupLabel}|${groupIndex}`} aria-label={groupLabel || undefined}>
            {(groupLabel || group.icon || group.iconUrl) && (
              <div className="navigation-group-label">
                {(group.icon || group.iconUrl) && (
                  <NavigationIcon name={group.icon} url={group.iconUrl} className="navigation-group-icon" />
                )}
                {groupLabel && <span className="navigation-group-title truncate">{groupLabel}</span>}
              </div>
            )}
            <NavigationTree
              items={group.items ?? []}
              currentUrl={navigationProps.currentUrl}
              permissions={navigationProps.permissions}
              tree={navigationProps.tree}
              collapsible={navigationProps.collapsible}
              expanded={navigationProps.expanded}
              onToggle={navigationProps.onToggle}
              onNavigate={onNavigate}
              pathPrefix={`${namespace}.${groupIndex}`}
            />
          </section>
        );
      })}
    </div>
  );
}

function MobileNavigation({
  open,
  onOpenChange,
  side,
  branding,
  title,
  groups,
  namespace,
  navigationProps,
  onNavigate,
  sidebarFooter,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  side: NavigationSide;
  branding?: NavigationBranding;
  title: string;
  groups: NavigationGroup[];
  namespace: string;
  navigationProps: NavigationRenderingProps;
  onNavigate: () => void;
  sidebarFooter?: ReactNode;
}) {
  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetTrigger asChild>
        <Button type="button" variant="ghost" size="icon" aria-label="Open navigation" className="quaestor-mobile-trigger md:hidden">
          <Menu className="size-4" aria-hidden="true" />
        </Button>
      </SheetTrigger>
      <SheetContent
        side={side}
        className="quaestor-mobile-navigation w-80 max-w-[85vw] gap-0 p-0 sm:max-w-sm"
        aria-label="Primary navigation"
      >
        <SheetTitle className="sr-only">Primary navigation</SheetTitle>
        <SheetDescription className="sr-only">Site navigation</SheetDescription>
        <SidebarContent
          branding={<NavigationBrandingView branding={branding} title={title} onNavigate={onNavigate} />}
          groups={groups}
          namespace={namespace}
          navigationProps={navigationProps}
          onNavigate={onNavigate}
          sidebarFooter={sidebarFooter}
        />
      </SheetContent>
    </Sheet>
  );
}

function collectActiveBranchIds(
  groups: NavigationGroup[],
  currentUrl: string | undefined,
  permissions: Set<string>,
  tree = true,
): string[] {
  if (!tree || !currentUrl) return [];
  const ids: string[] = [];
  const perms = permissions ?? new Set<string>();

  function visit(item: NavigationItem, path: string, ancestors: NavigationItem[] = []): void {
    if (!item || ancestors.includes(item)) return;
    const children = Array.isArray(item.children) ? item.children : [];
    if (children.length === 0) return;
    if (itemContainsCurrent(item, currentUrl, perms)) ids.push(navigationItemId(item, path));
    const nextAncestors = [...ancestors, item];
    for (let childIndex = 0; childIndex < children.length; childIndex += 1) {
      const child = children[childIndex];
      if (child) visit(child, `${path}.${childIndex}`, nextAncestors);
    }
  }

  // Logical paths omit the rendering surface; expansion is shared across desktop/mobile/top.
  for (let groupIndex = 0; groupIndex < groups.length; groupIndex += 1) {
    const group = groups[groupIndex];
    if (!group) continue;
    const items = Array.isArray(group.items) ? group.items : [];
    for (let itemIndex = 0; itemIndex < items.length; itemIndex += 1) {
      const item = items[itemIndex];
      if (item) visit(item, `${groupIndex}.${itemIndex}`);
    }
  }
  return [...new Set(ids)];
}

function ThemeToggle({ theme, setTheme }: { theme: Theme; setTheme: (t: Theme) => void }) {
  const t = useT();
  const next: Theme = theme === "light" ? "dark" : theme === "dark" ? "system" : "light";
  const IconCmp = theme === "light" ? Sun : theme === "dark" ? Moon : Monitor;
  return (
    <Button variant="ghost" size="icon" onClick={() => setTheme(next)} aria-label={t("theme.toggle")}>
      <IconCmp className="size-4" />
    </Button>
  );
}

export { Separator };
