/** Horizontal top navigation bar with grouped popovers. */
import { useState, type ReactNode } from "react";
import { ChevronDown } from "lucide-react";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import { cn } from "@/lib/utils";
import { useT } from "@/lib/i18n";
import type { NavigationBranding, NavigationGroup } from "@quaestor/spec";
import { NavigationBranding as NavigationBrandingView } from "./NavigationBranding";
import { NavigationIcon, NavigationLink, NavigationTree, navigationLabel } from "./NavigationTree";
import { canSeeNavigation, isCurrentPage, itemContainsCurrent } from "./navigation";
import type { NavigationRenderingProps } from "./navigation-rendering";

export function TopNavigation({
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
      <nav
        className="quaestor-top-nav hidden min-w-0 flex-1 items-center justify-start gap-1 overflow-x-auto md:flex"
        aria-label={t("nav.primary")}
      >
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
  const t = useT();
  const [open, setOpen] = useState(false);
  const items = group.items ?? [];
  const active = items.some((item) =>
    itemContainsCurrent(item, navigationProps.currentUrl, navigationProps.permissions),
  );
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
        {(onlyItem.icon || onlyItem.iconUrl) && (
          <NavigationIcon name={onlyItem.icon} url={onlyItem.iconUrl} className="navigation-group-icon" />
        )}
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
          {(group.icon || group.iconUrl) && (
            <NavigationIcon name={group.icon} url={group.iconUrl} className="navigation-group-icon" />
          )}
          <span className="max-w-36 truncate">{groupLabel || onlyItemLabel}</span>
          <ChevronDown className="size-3.5 opacity-60" aria-hidden="true" />
        </button>
      </PopoverTrigger>
      <PopoverContent
        align="start"
        aria-label={groupLabel || t("nav.group")}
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
