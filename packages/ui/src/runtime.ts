/**
 * Runtime customization API exposed to host pages as `window.Quaestor`.
 *
 * Load a plain script before the bundle (or push functions into
 * `window.QuaestorCustomizations`) to register custom widgets and column
 * renderers without rebuilding the UI.
 */
import { registerWidget, widgetRegistry } from "./widgets/widget-registry";
import { registerColumnRenderer, columnRendererRegistry } from "./engines/list/column-renderer-registry";
import { registerBuiltinWidgets } from "./widgets/register-builtins";

export interface QuaestorRuntimeApi {
  registerWidget: typeof registerWidget;
  registerColumnRenderer: typeof registerColumnRenderer;
  widgetRegistry: typeof widgetRegistry;
  columnRendererRegistry: typeof columnRendererRegistry;
  registerBuiltinWidgets: typeof registerBuiltinWidgets;
}

declare global {
  interface Window {
    Quaestor?: QuaestorRuntimeApi;
    /** Functions run before the Inertia app mounts (load this script first). */
    QuaestorCustomizations?: Array<(api: QuaestorRuntimeApi) => void>;
  }
}

/** Build the API object without touching any global. */
export function createRuntimeApi(): QuaestorRuntimeApi {
  return {
    registerWidget,
    registerColumnRenderer,
    widgetRegistry,
    columnRendererRegistry,
    registerBuiltinWidgets,
  };
}

/**
 * Expose the runtime API on `target` (window by default) and run any
 * pre-registered customizers. Returns the merged API actually exposed.
 */
export function installQuaestorRuntime(target: Window = window): QuaestorRuntimeApi {
  const api = createRuntimeApi();
  const merged = { ...api, ...(target.Quaestor ?? {}) };
  target.Quaestor = merged;
  for (const customize of target.QuaestorCustomizations ?? []) {
    customize(merged);
  }
  return merged;
}
