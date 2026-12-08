/** AppLayout — sidebar nav groups + breadcrumbs + notifications (Sonner) + theme toggle. */
import { useEffect, useRef, type ReactNode } from "react";
import { Link } from "@inertiajs/react";
import { Sun, Moon, Monitor, icons, type LucideProps } from "lucide-react";
import { toast } from "sonner";
import { Toaster } from "@/components/ui/sonner";
import { Button } from "@/components/ui/button";
import { Separator } from "@/components/ui/separator";
import { ScrollArea } from "@/components/ui/scroll-area";
import { TooltipProvider } from "@/components/ui/tooltip";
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
import type { Breadcrumb as Crumb, NavigationGroup, SharedProps } from "@quaestor/spec";

export interface AppLayoutProps {
  children: ReactNode;
  /** Sidebar navigation groups. */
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
}

export function AppLayout(props: AppLayoutProps) {
  return (
    <ThemeProvider>
      <TooltipProvider>
        <AppLayoutInner {...props} />
        <Toaster richColors position="top-right" />
      </TooltipProvider>
    </ThemeProvider>
  );
}

function AppLayoutInner({ children, navigation = [], title = "Quaestor", breadcrumbs = [], currentUrl, permissions, flash, sidebarFooter }: AppLayoutProps) {
  const { theme, setTheme } = useTheme();
  const perms = new Set(permissions ?? []);
  const lastFlash = useRef<string>("");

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

  function canSee(permission?: string): boolean {
    if (!permission) return true;
    if (perms.size === 0) return true; // no info -> show
    return perms.has(permission);
  }

  return (
    <div className="flex min-h-screen bg-background text-foreground">
      {/* Sidebar */}
      <aside className="hidden w-64 shrink-0 border-r md:block">
        <div className="flex h-14 items-center gap-2 border-b px-4 font-semibold">
          {title}
        </div>
        <ScrollArea className="h-[calc(100vh-3.5rem)]">
          <nav className="space-y-4 p-3">
            {navigation.map((group, gi) => (
              <div key={group.label ?? gi}>
                {group.label && <div className="px-2 py-1 text-xs font-medium uppercase text-muted-foreground">{group.label}</div>}
                <div className="space-y-0.5">
                  {group.items
                    .filter((item) => canSee(item.permission))
                    .map((item) => {
                      const active = currentUrl ? currentUrl.startsWith(item.url) : false;
                      return (
                        <Link
                          key={item.resource + item.url}
                          href={item.url}
                          className={cn(
                            "flex items-center gap-2 rounded-md px-2 py-1.5 text-sm transition-colors hover:bg-accent hover:text-accent-foreground",
                            active && "bg-accent text-accent-foreground font-medium",
                          )}
                        >
                          {item.icon && <Icon name={item.icon} />}
                          <span className="truncate">{item.label}</span>
                        </Link>
                      );
                    })}
                </div>
              </div>
            ))}
            {navigation.length === 0 && <p className="px-2 text-sm text-muted-foreground">Нет ресурсов.</p>}
          </nav>
          {sidebarFooter && <div className="border-t p-3">{sidebarFooter}</div>}
        </ScrollArea>
      </aside>

      {/* Main */}
      <div className="flex min-w-0 flex-1 flex-col">
        <header className="flex h-14 items-center justify-between border-b px-4 md:px-6">
          <Breadcrumb>
            <BreadcrumbList>
              {breadcrumbs.map((b, i) => (
                <span key={i} className="contents">
                  {i > 0 && <BreadcrumbSeparator />}
                  <BreadcrumbItem>
                    {b.url && i < breadcrumbs.length - 1 ? (
                      <BreadcrumbLink href={b.url}>{b.label}</BreadcrumbLink>
                    ) : (
                      <BreadcrumbPage>{b.label}</BreadcrumbPage>
                    )}
                  </BreadcrumbItem>
                </span>
              ))}
            </BreadcrumbList>
          </Breadcrumb>
          <ThemeToggle theme={theme} setTheme={setTheme} />
        </header>
        <main className="flex-1 p-4 md:p-6">{children}</main>
      </div>
    </div>
  );
}

function ThemeToggle({ theme, setTheme }: { theme: Theme; setTheme: (t: Theme) => void }) {
  const next: Theme = theme === "light" ? "dark" : theme === "dark" ? "system" : "light";
  const IconCmp = theme === "light" ? Sun : theme === "dark" ? Moon : Monitor;
  return (
    <Button variant="ghost" size="icon" onClick={() => setTheme(next)} aria-label="Переключить тему">
      <IconCmp className="size-4" />
    </Button>
  );
}

/** Render a lucide icon by name (kebab/snake/camel -> PascalCase). */
function Icon({ name }: { name: string }) {
  const key = pascalCase(name);
  const Cmp = (icons as unknown as Record<string, React.ComponentType<LucideProps>>)[key];
  return Cmp ? <Cmp className="size-4 text-muted-foreground" /> : null;
}

function pascalCase(s: string): string {
  return s
    .replace(/[^a-zA-Z0-9]+/g, " ")
    .split(" ")
    .filter(Boolean)
    .map((w) => w.charAt(0).toUpperCase() + w.slice(1))
    .join("");
}

export { Separator };
