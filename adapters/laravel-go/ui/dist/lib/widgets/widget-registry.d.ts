/**
 * WidgetRegistry — maps widget type names to React components.
 * Built-ins registered separately; `register` adds custom widgets.
 */
import type { ComponentType } from "react";
import type { FieldSchema, SelectOption } from "@quaestor/spec";
import type { Control } from "react-hook-form";
/** Props handed to every widget. Framework-agnostic; no backend types. */
export interface WidgetProps<V = unknown> {
    /** Fully-qualified RHF field name. */
    name: string;
    value: V;
    onChange: (value: V) => void;
    onBlur?: () => void;
    schema: FieldSchema;
    disabled?: boolean;
    readonly?: boolean;
    /** Validation error message, if any. */
    error?: string;
    /** Preloaded options (select/radio/relation). */
    options?: SelectOption[];
    /** RHF control for widgets that manage nested arrays (repeater). */
    control?: Control;
    /** Base URL for the upload endpoint. */
    uploadUrl?: string;
    /** Resource name, used for upload permission scoping. */
    resourceName?: string;
    /** Called to fetch relation options for async search. */
    onRelationSearch?: (query: string) => Promise<SelectOption[]>;
    /** Render a RelationManager trigger. */
    renderRelationManager?: () => React.ReactNode;
}
export type WidgetComponent<V = any> = ComponentType<WidgetProps<V>>;
export declare class WidgetRegistry {
    private widgets;
    register(type: string, component: WidgetComponent): this;
    /** Register a custom widget under a name; fields reference it. */
    registerCustomWidget(name: string, component: WidgetComponent): this;
    unregister(type: string): this;
    has(type: string): boolean;
    get(type: string): WidgetComponent | undefined;
    /** Resolve a widget, falling back to a registered custom or `custom`. */
    resolve(schema: FieldSchema): WidgetComponent | undefined;
    list(): string[];
}
/** Global registry instance shared by FormEngine. */
export declare const widgetRegistry: WidgetRegistry;
/** Register a custom widget on the global registry. */
export declare function registerWidget(name: string, component: WidgetComponent): void;
