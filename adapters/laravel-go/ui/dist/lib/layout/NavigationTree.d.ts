import type { ReactNode } from "react";
import type { NavigationItem } from "@quaestor/spec";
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
export declare function NavigationIcon({ name, url, className, }: {
    name?: string;
    url?: string;
    className?: string;
}): import("react").JSX.Element | null;
/** Inertia link for app routes; plain anchor for external URLs and non-http schemes. */
export declare function NavigationLink({ href, className, ariaCurrent, onNavigate, children, }: {
    href: unknown;
    className?: string;
    ariaCurrent?: "page";
    onNavigate?: () => void;
    children: ReactNode;
}): import("react").JSX.Element;
/** Coerce runtime label values to a safe React text child. */
export declare function navigationLabel(value: unknown): string;
export declare function NavigationTree(props: NavigationTreeProps): import("react").JSX.Element;
/** Render a Lucide icon by name (kebab/snake/camel -> PascalCase). */
export declare function pascalCase(value: string): string;
