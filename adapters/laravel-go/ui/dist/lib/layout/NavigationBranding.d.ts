import type { NavigationBranding as NavigationBrandingConfig } from "@quaestor/spec";
export declare function NavigationBranding({ branding, title, onNavigate, }: {
    branding?: NavigationBrandingConfig;
    title: string;
    /** Called for in-Sheet navigation; used to close mobile drawers. */
    onNavigate?: () => void;
}): import("react").JSX.Element;
