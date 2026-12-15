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
export function createRuntimeApi(): QuaestorRuntimeApi {
  return {
    registerWidget,
    registerColumnRenderer,
    widgetRegistry,
    columnRendererRegistry,
    registerBuiltinWidgets,
  };
}

/** The API most recently installed on each target (late customizers get it). */
const installedApis = new WeakMap<Window, QuaestorRuntimeApi>();
/** Customizers already applied per target, so re-installing never re-runs them. */
const appliedCustomizers = new WeakMap<Window, Set<RuntimeCustomizer>>();
/** Queues whose `push` already runs late customizers immediately. */
const armedQueues = new WeakSet<RuntimeCustomizer[]>();

function appliedFor(target: Window): Set<RuntimeCustomizer> {
  let applied = appliedCustomizers.get(target);
  if (!applied) {
    applied = new Set();
    appliedCustomizers.set(target, applied);
  }
  return applied;
}

/** Run every not-yet-applied customizer in `queue` against the installed API. */
function flushQueue(target: Window, queue: RuntimeCustomizer[]): void {
  const api = installedApis.get(target);
  if (!api) return;
  const applied = appliedFor(target);
  // Copy: a customizer may itself push into the queue.
  for (const customize of [...queue]) {
    if (applied.has(customize)) continue;
    applied.add(customize);
    customize(api);
  }
}

/** Make `queue.push` apply new customizers immediately (once per array). */
function armQueue(target: Window, queue: RuntimeCustomizer[]): void {
  if (armedQueues.has(queue)) return;
  armedQueues.add(queue);
  const push = queue.push.bind(queue);
  queue.push = (...customizers: RuntimeCustomizer[]) => {
    const length = push(...customizers);
    flushQueue(target, queue);
    return length;
  };
}

/**
 * Expose the runtime API on `target` (window by default) and run any
 * pre-registered customizers. Returns the merged API actually exposed.
 *
 * The `QuaestorCustomizations` queue stays live: pushing or assigning to it
 * after install runs the new customizers right away instead of silently
 * dropping them.
 */
export function installQuaestorRuntime(target: Window = window): QuaestorRuntimeApi {
  const api = createRuntimeApi();
  const merged = { ...api, ...(target.Quaestor ?? {}) };
  target.Quaestor = merged;
  installedApis.set(target, merged);

  let queue: RuntimeCustomizer[] = target.QuaestorCustomizations ?? [];
  Object.defineProperty(target, "QuaestorCustomizations", {
    configurable: true,
    enumerable: true,
    get: () => queue,
    set: (next: RuntimeCustomizer[] | undefined) => {
      queue = next ?? [];
      armQueue(target, queue);
      flushQueue(target, queue);
    },
  });
  armQueue(target, queue);
  flushQueue(target, queue);
  return merged;
}
