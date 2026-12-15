/** Column renderer registry (Open/Closed for list cells). */
import type { ReactNode } from "react";
import type { ColumnSchema, ResourceRecord } from "@quaestor/spec";

export type ColumnRenderer = (value: unknown, column: ColumnSchema, record: ResourceRecord) => ReactNode;

export class ColumnRendererRegistry {
  private renderers = new Map<string, ColumnRenderer>();

  register(name: string, renderer: ColumnRenderer): this {
    this.renderers.set(name, renderer);
    return this;
  }

  registerCustomRenderer(name: string, renderer: ColumnRenderer): this {
    return this.register(name, renderer);
  }

  unregister(name: string): this {
    this.renderers.delete(name);
    return this;
  }

  has(name: string): boolean {
    return this.renderers.has(name);
  }

  get(name: string): ColumnRenderer | undefined {
    return this.renderers.get(name);
  }

  /** Registered renderer names, sorted for stable display/debugging. */
  list(): string[] {
    return [...this.renderers.keys()].sort();
  }

  /** `column.renderer` name wins; else type renderer; else undefined. */
  resolve(column: ColumnSchema): ColumnRenderer | undefined {
    if (column.renderer) return this.renderers.get(column.renderer);
    return this.renderers.get(column.type ?? "text");
  }
}

export const columnRendererRegistry = new ColumnRendererRegistry();

export function registerColumnRenderer(name: string, renderer: ColumnRenderer): void {
  columnRendererRegistry.registerCustomRenderer(name, renderer);
}
