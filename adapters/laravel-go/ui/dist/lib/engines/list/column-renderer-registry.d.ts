/** Column renderer registry (Open/Closed for list cells). */
import type { ReactNode } from "react";
import type { ColumnSchema, ResourceRecord } from "@quaestor/spec";
export type ColumnRenderer = (value: unknown, column: ColumnSchema, record: ResourceRecord) => ReactNode;
export declare class ColumnRendererRegistry {
    private renderers;
    register(name: string, renderer: ColumnRenderer): this;
    registerCustomRenderer(name: string, renderer: ColumnRenderer): this;
    unregister(name: string): this;
    has(name: string): boolean;
    get(name: string): ColumnRenderer | undefined;
    /** Registered renderer names, sorted for stable display/debugging. */
    list(): string[];
    /** `column.renderer` name wins; else type renderer; else undefined. */
    resolve(column: ColumnSchema): ColumnRenderer | undefined;
}
export declare const columnRendererRegistry: ColumnRendererRegistry;
export declare function registerColumnRenderer(name: string, renderer: ColumnRenderer): void;
