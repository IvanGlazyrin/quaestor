import type { ListProps, NavigationGroup } from "@quaestor/spec";
export interface ResourceIndexProps extends ListProps {
    navigation?: NavigationGroup[];
    permissions?: string[];
    currentUrl?: string;
}
export default function ResourceIndex(props: ResourceIndexProps): import("react").JSX.Element;
