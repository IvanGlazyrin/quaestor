/** Horizontal top navigation bar with grouped popovers. */
import { type ReactNode } from "react";
import type { NavigationBranding, NavigationGroup } from "@quaestor/spec";
import type { NavigationRenderingProps } from "./navigation-rendering";
export declare function TopNavigation({ branding, title, groups, navigationProps, mobileNavigation, onNavigate, sidebarFooter, }: {
    branding?: NavigationBranding;
    title: string;
    groups: NavigationGroup[];
    navigationProps: NavigationRenderingProps;
    mobileNavigation: ReactNode;
    onNavigate?: () => void;
    sidebarFooter?: ReactNode;
}): import("react").JSX.Element;
