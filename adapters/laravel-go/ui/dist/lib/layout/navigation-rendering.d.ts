/** Shared props for navigation rendering surfaces (sidebar, mobile sheet, top bar). */
export interface NavigationRenderingProps {
    currentUrl?: string;
    permissions: Set<string>;
    tree: boolean;
    collapsible: boolean;
    expanded: Set<string>;
    onToggle: (id: string, open: boolean) => void;
}
