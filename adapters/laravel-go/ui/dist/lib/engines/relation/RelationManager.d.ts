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
/** Modal presentation (default). */
export declare function RelationManager({ triggerLabel, ...props }: RelationManagerProps): import("react").JSX.Element;
export interface RelationDrawerProps extends RelationManagerProps {
    /** Edge the drawer slides from. Defaults to `right`. */
    side?: "top" | "right" | "bottom" | "left";
}
/**
 * Drawer (Sheet) presentation of {@link RelationManager} for side panels and
 * narrow viewports: identical content and callbacks, only the shell differs.
 */
export declare function RelationDrawer({ side, ...props }: RelationDrawerProps): import("react").JSX.Element;
