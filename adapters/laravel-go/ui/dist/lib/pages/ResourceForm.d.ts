import type { FormProps, NavigationGroup } from "@quaestor/spec";
export interface ResourceFormProps extends FormProps {
    navigation?: NavigationGroup[];
    permissions?: string[];
    currentUrl?: string;
}
export default function ResourceForm(props: ResourceFormProps): import("react").JSX.Element;
