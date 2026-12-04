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
  /** Called to fetch relation options for async search. */
  onRelationSearch?: (query: string) => Promise<SelectOption[]>;
  /** Render a RelationManager trigger. */
  renderRelationManager?: () => React.ReactNode;
}

/** Option-bearing widgets (select/radio/relation). */
export interface OptionsWidgetProps<V = unknown> extends WidgetProps<V> {
  options?: SelectOption[];
}

/** Relation widgets. */
export interface RelationWidgetProps<V = unknown> extends OptionsWidgetProps<V> {
  /** Called to fetch relation options for async search. */
  onRelationSearch?: (query: string) => Promise<SelectOption[]>;
  /** Render a RelationManager trigger. */
  renderRelationManager?: () => React.ReactNode;
}

/** Repeater widget (manages nested arrays). */
export interface RepeaterWidgetProps<V = unknown> extends WidgetProps<V> {
  /** RHF control for nested `useFieldArray`. */
  control?: Control;
}

/** fileupload widget. */
export interface UploadWidgetProps<V = unknown> extends WidgetProps<V> {
  /** Base URL for the upload endpoint. */
  uploadUrl?: string;
}

/**
 * Superset passed by FieldRenderer; individual widgets take only what they
 * need (they structurally accept this superset).
 */
export interface AnyWidgetProps<V = unknown> extends WidgetProps<V> {
  options?: SelectOption[];
  control?: Control;
  uploadUrl?: string;
  onRelationSearch?: (query: string) => Promise<SelectOption[]>;
  renderRelationManager?: () => React.ReactNode;
}

export type WidgetComponent<V = any> = ComponentType<WidgetProps<V>>;

export class WidgetRegistry {
  private widgets = new Map<string, WidgetComponent<any>>();

  register(type: string, component: WidgetComponent): this {
    this.widgets.set(type, component);
    return this;
  }

  /** Register a custom widget under a name; fields reference it. */
  registerCustomWidget(name: string, component: WidgetComponent): this {
    return this.register(name, component);
  }

  unregister(type: string): this {
    this.widgets.delete(type);
    return this;
  }

  has(type: string): boolean {
    return this.widgets.has(type);
  }

  get(type: string): WidgetComponent | undefined {
    return this.widgets.get(type);
  }

  /** Resolve a widget, falling back to a registered custom or `custom`. */
  resolve(schema: FieldSchema): WidgetComponent | undefined {
    const type = schema.type;
    if (type === "custom" && schema.widget) {
      return this.widgets.get(schema.widget) ?? this.widgets.get("custom");
    }
    return this.widgets.get(type) ?? this.widgets.get(schema.widget ?? "") ?? this.widgets.get("custom");
  }

  list(): string[] {
    return [...this.widgets.keys()].sort();
  }
}

/** Global registry instance shared by FormEngine. */
export const widgetRegistry = new WidgetRegistry();

/** Register a custom widget on the global registry. */
export function registerWidget(name: string, component: WidgetComponent): void {
  widgetRegistry.registerCustomWidget(name, component);
}
