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

// `any` is deliberate: the registry is heterogeneous, and a narrower default
// (unknown/never) breaks assignment of concrete widgets under props contravariance.
// eslint-disable-next-line @typescript-eslint/no-explicit-any -- heterogeneous widget registry, mirrors React's own ElementType<any>
export type WidgetComponent<V = any> = ComponentType<WidgetProps<V>>;

export class WidgetRegistry {
  // eslint-disable-next-line @typescript-eslint/no-explicit-any -- stores widgets with different value types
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
