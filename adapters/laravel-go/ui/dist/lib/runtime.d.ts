/**
 * Runtime customization API exposed to host pages as `window.Quaestor`.
 *
 * Load a plain script before the bundle (or push functions into
 * `window.QuaestorCustomizations`) to register custom widgets and column
 * renderers without rebuilding the UI. Customizers added after the bundle
 * installed the runtime run immediately; `push` and plain assignment both work.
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
type RuntimeCustomizer = (api: QuaestorRuntimeApi) => void;
declare global {
    interface Window {
        Quaestor?: QuaestorRuntimeApi;
        /**
         * Functions run against the runtime API. Entries present before install
         * run at install; entries pushed or assigned later run immediately.
         */
        QuaestorCustomizations?: RuntimeCustomizer[];
    }
}
/** Build the API object without touching any global. */
export declare function createRuntimeApi(): QuaestorRuntimeApi;
/**
 * Expose the runtime API on `target` (window by default) and run any
 * pre-registered customizers. Returns the merged API actually exposed.
 *
 * The `QuaestorCustomizations` queue stays live: pushing or assigning to it
 * after install runs the new customizers right away instead of silently
 * dropping them.
 */
export declare function installQuaestorRuntime(target?: Window): QuaestorRuntimeApi;
export {};
