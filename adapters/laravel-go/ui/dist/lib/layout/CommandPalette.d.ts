import type { NavigationGroup } from "@quaestor/spec";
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
export declare function collectPaletteEntries(groups: NavigationGroup[], permissions?: Set<string>): PaletteEntry[];
export declare function CommandPalette({ groups, open, onOpenChange, currentUrl, onNavigate, permissions }: CommandPaletteProps): import("react").JSX.Element;
