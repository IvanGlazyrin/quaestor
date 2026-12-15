import type { RelationManagerData } from "@quaestor/spec";
export interface RelationActionsArgs {
    baseUrl: string;
    recordId: string;
    relation: string;
    enabled: boolean;
    onData: (data: RelationManagerData) => void;
}
export interface RelationActions {
    onAttach?: (id: string | number, pivot?: Record<string, unknown>) => Promise<void>;
    onDetach?: (id: string | number) => Promise<void>;
    onUpdatePivot?: (id: string | number, pivot: Record<string, unknown>) => Promise<void>;
    onCreate?: (values: Record<string, unknown>) => Promise<void>;
    onDelete?: (id: string | number) => Promise<void>;
}
export declare function useRelationActions({ baseUrl, recordId, relation, enabled, onData, }: RelationActionsArgs): RelationActions;
