/** AppLayout — configurable navigation + breadcrumbs + notifications (Sonner) + theme toggle. */
import { useEffect, useRef, useState, type ReactNode } from "react";
import { Search } from "lucide-react";
import { toast } from "sonner";
import { Toaster } from "@/components/ui/sonner";
import { Separator } from "@/components/ui/separator";
import { TooltipProvider } from "@/components/ui/tooltip";
import {
  Breadcrumb,
  BreadcrumbItem,
  BreadcrumbLink,
  BreadcrumbList,
  BreadcrumbPage,
  BreadcrumbSeparator,
} from "@/components/ui/breadcrumb";
import { ThemeProvider, useTheme } from "./theme";
import { cn } from "@/lib/utils";
import { I18nProvider, useT } from "@/lib/i18n";
import type {
  Breadcrumb as Crumb,
  NavigationBranding,
  NavigationConfig,
  NavigationGroup,
  SharedProps,
} from "@quaestor/spec";
import { NavigationBranding as NavigationBrandingView } from "./NavigationBranding";
import { CommandPalette } from "./CommandPalette";
import { declaredPermissions, filterNavigationGroups, normalizeNavigationConfig, safeLinkHref } from "./navigation";
import { collectActiveBranchIds } from "./navigation-expansion";
import { MobileNavigation, SidebarContent } from "./SidebarContent";
import { ThemeToggle } from "./ThemeToggle";
import { TopNavigation } from "./TopNavigation";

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

/** Keyboard hint matching the platform; Ctrl+K everywhere except Apple devices. */
function paletteShortcut(): string {
  if (typeof navigator === "undefined") return "Ctrl K";
  return /Mac|iPhone|iPad|iPod/i.test(navigator.platform || navigator.userAgent) ? "⌘K" : "Ctrl K";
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
  // undefined = no permission info (show everything); [] = explicitly no permissions.
  const perms = Array.isArray(permissions) ? new Set(permissions) : undefined;
  // Renderers below require a Set, so "no info" grants every permission the tree declares.
  const renderPerms = perms ?? declaredPermissions(Array.isArray(navigation) ? navigation : []);
  const config = normalizeNavigationConfig(navigationConfig);
  const filteredNavigation = filterNavigationGroups(Array.isArray(navigation) ? navigation : [], perms);
  const callerTitle = nonBlank(title) ? title : "Quaestor";
  const safeTitle = typeof branding?.title === "string" && branding.title.trim() ? branding.title : callerTitle;
  const lastFlash = useRef<string>("");
  const [expanded, setExpanded] = useState<Set<string>>(new Set());
  const [mobileOpen, setMobileOpen] = useState(false);
  const [paletteOpen, setPaletteOpen] = useState(false);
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
    const active = collectActiveBranchIds(filteredNavigation, currentUrl, renderPerms, config.tree);
    setExpanded((previous) => new Set([...saved, ...previous, ...active]));
    // Mount restoration; current-URL changes are handled separately and never remove user choices.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  // Entering an active route expands permitted ancestors but does not collapse anything.
  useEffect(() => {
    if (!config.collapsible || !config.tree) return;
    const active = collectActiveBranchIds(filteredNavigation, currentUrl, renderPerms, config.tree);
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
    permissions: renderPerms,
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
      className={cn(
        "quaestor-shell quaestor-admin flex min-h-screen bg-background text-foreground",
        config.layout === "top" && "flex-col",
      )}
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
            {config.layout === "sidebar" && (hasNavigation || branding) && (
              <div className="md:hidden">{brandingView}</div>
            )}
            {breadcrumb}
          </div>
          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={() => setPaletteOpen(true)}
              aria-label={t("common.search")}
              aria-keyshortcuts="Control+K Meta+K"
              className="inline-flex h-8 items-center gap-2 rounded-lg border border-input bg-transparent px-2.5 text-sm text-muted-foreground transition-colors outline-none hover:bg-accent hover:text-accent-foreground focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/50"
            >
              <Search className="size-4" aria-hidden="true" />
              <span className="hidden sm:inline">{t("common.search")}</span>
              <kbd
                aria-hidden="true"
                className="hidden items-center rounded border bg-muted px-1.5 font-mono text-[10px] font-medium sm:inline-flex"
              >
                {paletteShortcut()}
              </kbd>
            </button>
            {themeToggle}
          </div>
        </div>
        <main className="flex-1 p-4 md:p-6">{children}</main>
      </div>

      <CommandPalette
        groups={filteredNavigation}
        open={paletteOpen}
        onOpenChange={setPaletteOpen}
        currentUrl={currentUrl}
        permissions={perms}
      />
    </div>
  );
}

export { Separator };
