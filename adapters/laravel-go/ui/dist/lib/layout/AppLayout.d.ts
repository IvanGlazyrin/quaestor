/** AppLayout — configurable navigation + breadcrumbs + notifications (Sonner) + theme toggle. */
import { type ReactNode } from "react";
import { Separator } from "@/components/ui/separator";
import type { Breadcrumb as Crumb, NavigationBranding, NavigationConfig, NavigationGroup, SharedProps } from "@quaestor/spec";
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
export declare function AppLayout(props: AppLayoutProps): import("react").JSX.Element;
export { Separator };
