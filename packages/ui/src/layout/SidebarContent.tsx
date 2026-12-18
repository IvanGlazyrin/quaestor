/** Sidebar and mobile-sheet navigation content. */
import type { ReactNode } from "react";
import { Menu } from "lucide-react";
import { Button } from "@/components/ui/button";
import { ScrollArea } from "@/components/ui/scroll-area";
import { Sheet, SheetContent, SheetDescription, SheetTitle, SheetTrigger } from "@/components/ui/sheet";
import { useT } from "@/lib/i18n";
import type { NavigationBranding, NavigationGroup, NavigationSide } from "@quaestor/spec";
import { NavigationBranding as NavigationBrandingView } from "./NavigationBranding";
import { NavigationIcon, NavigationTree, navigationLabel } from "./NavigationTree";
import type { NavigationRenderingProps } from "./navigation-rendering";

export function SidebarContent({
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
        <nav className="quaestor-navigation p-3" aria-label={t("nav.primary")}>
          <NavigationGroups
            groups={groups}
            namespace={namespace}
            navigationProps={navigationProps}
            onNavigate={onNavigate}
          />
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
          <section
            className="navigation-group"
            key={`${groupLabel}|${groupIndex}`}
            aria-label={groupLabel || undefined}
          >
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

export function MobileNavigation({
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
  const t = useT();
  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetTrigger asChild>
        <Button
          type="button"
          variant="ghost"
          size="icon"
          aria-label={t("nav.open")}
          className="quaestor-mobile-trigger md:hidden"
        >
          <Menu className="size-4" aria-hidden="true" />
        </Button>
      </SheetTrigger>
      <SheetContent
        side={side}
        className="quaestor-mobile-navigation w-80 max-w-[85vw] gap-0 p-0 sm:max-w-sm"
        aria-label={t("nav.primary")}
      >
        <SheetTitle className="sr-only">{t("nav.primary")}</SheetTitle>
        <SheetDescription className="sr-only">{t("nav.site")}</SheetDescription>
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
