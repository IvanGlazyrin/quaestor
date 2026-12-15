/** Sidebar and mobile-sheet navigation content. */
import type { ReactNode } from "react";
import type { NavigationBranding, NavigationGroup, NavigationSide } from "@quaestor/spec";
import type { NavigationRenderingProps } from "./navigation-rendering";
export declare function SidebarContent({ branding, groups, namespace, navigationProps, onNavigate, sidebarFooter, }: {
    branding: ReactNode;
    groups: NavigationGroup[];
    namespace: string;
    navigationProps: NavigationRenderingProps;
    onNavigate?: () => void;
    sidebarFooter?: ReactNode;
}): import("react").JSX.Element;
export declare function MobileNavigation({ open, onOpenChange, side, branding, title, groups, namespace, navigationProps, onNavigate, sidebarFooter, }: {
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
}): import("react").JSX.Element;
