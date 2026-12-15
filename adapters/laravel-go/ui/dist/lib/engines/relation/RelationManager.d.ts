import type { RelationManagerSchema, ResourceRecord, SelectOption } from "@quaestor/spec";
export interface RelationManagerProps {
    schema: RelationManagerSchema;
    /** Relation name on the parent. */
    relation: string;
    /** Currently attached records. */
    attached?: ResourceRecord[];
    /** All attachable options (for belongsToMany). */
    available?: SelectOption[];
    /** Attach an existing record by id; pivot values are sent for pivot relations. */
    onAttach?: (id: string | number, pivot?: Record<string, unknown>) => void | Promise<void>;
    /** Detach a record. */
    onDetach?: (id: string | number) => void | Promise<void>;
    /** Update pivot fields for an already attached record. */
    onUpdatePivot?: (id: string | number, pivot: Record<string, unknown>) => void | Promise<void>;
    /** Create a new related record (hasMany / belongsToMany). */
    onCreate?: (values: ResourceRecord) => void | Promise<void>;
    /** Delete a related record. */
    onDelete?: (id: string | number) => void | Promise<void>;
    /** Open state control. */
    triggerLabel?: string;
}
export declare function RelationManager(props: RelationManagerProps): import("react").JSX.Element;
export declare const RelationDrawer: typeof RelationManager;
