import type { PermissionKey, ResourceSchema } from "@quaestor/spec";
export interface NavigationTabProps {
    api: string;
    res: ResourceSchema;
    setRes: (next: ResourceSchema) => void;
    initialKeys: PermissionKey[];
    navigation: {
        label: string;
        items: unknown[];
    }[];
    onSave: () => Promise<void>;
    saving: boolean;
}
export declare function NavigationTab({ api, res, setRes, initialKeys, navigation, onSave, saving }: NavigationTabProps): import("react").JSX.Element;
