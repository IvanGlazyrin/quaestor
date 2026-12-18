/**
 * CommandPalette — Ctrl/Cmd+K quick navigation over the navigation tree.
 *
 * Navigation follows AppLayout's link conventions: internal app routes go
 * through Inertia (`router.visit`, the programmatic twin of `NavigationLink`),
 * while external / non-http URLs fall back to `window.location.assign`.
 * Callers (tests, custom routers) can intercept navigation with `onNavigate`.
 */
import { useEffect } from "react";
import { router } from "@inertiajs/react";
import type { NavigationGroup, NavigationItem } from "@quaestor/spec";
import {
  Command,
  CommandDialog,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from "@/components/ui/command";
import { useT } from "@/lib/i18n";
import { NavigationIcon, navigationLabel } from "./NavigationTree";
import { isCurrentPage, isInternalHref, safeLinkHref, canSeeNavigation } from "./navigation";

export interface PaletteEntry {
  /** Stable key: logical path + url + label. */
  id: string;
  label: string;
  /** Owning navigation group label, when any. */
  group?: string;
  url: string;
  icon?: string;
  iconUrl?: string;
}

export interface CommandPaletteProps {
  /** Navigation groups to search (already permission-filtered by AppLayout). */
  groups: NavigationGroup[];
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** Current URL, used to mark the active entry. */
  currentUrl?: string;
  /** Override navigation (tests / custom routers). Receives the raw URL. */
  onNavigate?: (url: string) => void;
  /** Granted permission keys; entries the user may not open are not listed. */
  permissions?: Set<string>;
}

/**
 * Flatten a navigation tree into ordered, deduplicated palette entries.
 * Items without a URL only contribute their children; cycles are guarded.
 * With `permissions`, a URL is listed only when the user may open it - the
 * sidebar renders denied parents as plain text, and the palette mirrors that.
 */
export function collectPaletteEntries(groups: NavigationGroup[], permissions?: Set<string>): PaletteEntry[] {
  const entries: PaletteEntry[] = [];
  const seen = new Set<string>();

  function visit(item: NavigationItem, group: string | undefined, path: string, ancestors: NavigationItem[]): void {
    if (!item || typeof item !== "object" || ancestors.includes(item)) return;
    if ((item as NavigationItem & { hidden?: boolean }).hidden === true) return;

    const label = navigationLabel(item.label);
    const url = typeof item.url === "string" ? item.url.trim() : "";
    if (url && (!permissions || canSeeNavigation(item, permissions))) {
      const id = `${path}|${url}|${label}`;
      if (!seen.has(id)) {
        seen.add(id);
        entries.push({ id, label: label || url, group, url, icon: item.icon, iconUrl: item.iconUrl });
      }
    }

    const children = Array.isArray(item.children) ? item.children : [];
    children.forEach((child, index) => visit(child, group, `${path}.${index}`, [...ancestors, item]));
  }

  (Array.isArray(groups) ? groups : []).forEach((group, groupIndex) => {
    const groupLabel = navigationLabel(group?.label) || undefined;
    const items = Array.isArray(group?.items) ? group.items : [];
    items.forEach((item, itemIndex) => visit(item, groupLabel, `${groupIndex}.${itemIndex}`, []));
  });

  return entries;
}

/** Group entries by navigation group, preserving first-appearance order. */
function groupEntries(entries: PaletteEntry[]): Array<[string, PaletteEntry[]]> {
  const grouped = new Map<string, PaletteEntry[]>();
  for (const entry of entries) {
    const key = entry.group ?? "";
    const bucket = grouped.get(key);
    if (bucket) bucket.push(entry);
    else grouped.set(key, [entry]);
  }
  return [...grouped.entries()];
}

/** Editable targets own Ctrl/Cmd+K while focused; the palette must not hijack it. */
function isEditableTarget(target: EventTarget | null): boolean {
  if (!(target instanceof HTMLElement)) return false;
  if (target.isContentEditable) return true;
  return Boolean(target.closest("input, textarea, select, [contenteditable], .cm-editor, .ProseMirror"));
}

export function CommandPalette({
  groups,
  open,
  onOpenChange,
  currentUrl,
  onNavigate,
  permissions,
}: CommandPaletteProps) {
  const t = useT();
  const entries = collectPaletteEntries(groups, permissions);

  useEffect(() => {
    function onKeyDown(event: KeyboardEvent): void {
      if (event.defaultPrevented || event.altKey) return;
      if (!(event.metaKey || event.ctrlKey)) return;
      if (event.key.toLowerCase() !== "k") return;
      // Inputs, textareas and rich-text/code editors own this key while focused.
      if (isEditableTarget(event.target)) return;
      event.preventDefault();
      onOpenChange(!open);
    }
    document.addEventListener("keydown", onKeyDown);
    return () => document.removeEventListener("keydown", onKeyDown);
  }, [open, onOpenChange]);

  function navigate(url: string): void {
    onOpenChange(false);
    if (onNavigate) {
      onNavigate(url);
      return;
    }
    const href = safeLinkHref(url, "/");
    if (isInternalHref(href)) router.visit(href);
    else window.location.assign(href);
  }

  return (
    <CommandDialog
      open={open}
      onOpenChange={onOpenChange}
      title={t("palette.title")}
      description={t("palette.description")}
      className="quaestor-command-palette"
    >
      <Command>
        <CommandInput placeholder={t("palette.placeholder")} aria-label={t("palette.placeholder")} />
        <CommandList>
          <CommandEmpty>{t("palette.noResults")}</CommandEmpty>
          {groupEntries(entries).map(([groupLabel, group]) => (
            <CommandGroup key={groupLabel || "__ungrouped"} heading={groupLabel || undefined}>
              {group.map((entry) => (
                <CommandItem
                  key={entry.id}
                  value={`${entry.label} ${entry.group ?? ""} ${entry.url}`}
                  onSelect={() => navigate(entry.url)}
                  data-checked={isCurrentPage(entry.url, currentUrl) || undefined}
                >
                  <NavigationIcon name={entry.icon} url={entry.iconUrl} />
                  <span className="truncate">{entry.label}</span>
                  {entry.group && (
                    <span className="ml-auto max-w-40 truncate text-xs text-muted-foreground">{entry.url}</span>
                  )}
                </CommandItem>
              ))}
            </CommandGroup>
          ))}
        </CommandList>
      </Command>
    </CommandDialog>
  );
}
