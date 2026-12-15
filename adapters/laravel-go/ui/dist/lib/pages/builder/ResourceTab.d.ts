import type { ResourceSchema } from "@quaestor/spec";
export interface ResourceTabProps {
    api: string;
    widgetTypes: string[];
    res: ResourceSchema;
    setRes: (next: ResourceSchema) => void;
    onSave: () => Promise<void>;
    saving: boolean;
    savedCrudUrl: string | null;
}
export declare function ResourceTab({ api, widgetTypes, res, setRes, onSave, saving, savedCrudUrl }: ResourceTabProps): import("react").JSX.Element;
