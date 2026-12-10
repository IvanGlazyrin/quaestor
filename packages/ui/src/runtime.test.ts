import { describe, it, expect, vi } from "vitest";
import { installQuaestorRuntime } from "./runtime";
import { widgetRegistry } from "./widgets/widget-registry";
import { columnRendererRegistry } from "./engines/list/column-renderer-registry";

function fakeWindow(customizers?: Window["QuaestorCustomizations"]): Window {
  return { QuaestorCustomizations: customizers } as unknown as Window;
}

describe("window.Quaestor runtime API", () => {
  it("exposes registries and runs pre-registered customizers", () => {
    const target = fakeWindow();
    const customizer = vi.fn((api) => {
      api.registerWidget("shout", () => null);
      api.registerColumnRenderer("mood", () => null);
    });
    target.QuaestorCustomizations = [customizer];

    const api = installQuaestorRuntime(target);

    expect(customizer).toHaveBeenCalledWith(api);
    expect(api.widgetRegistry).toBe(widgetRegistry);
    expect(api.columnRendererRegistry).toBe(columnRendererRegistry);
    expect(widgetRegistry.has("shout")).toBe(true);
    expect(columnRendererRegistry.has("mood")).toBe(true);
    expect(target.Quaestor).toBe(api);
  });

  it("merges with an API the host page installed earlier", () => {
    const target = fakeWindow();
    const hostRenderer = () => null;
    const host = { registerColumnRenderer: vi.fn().mockReturnValue(hostRenderer) };
    target.Quaestor = host as unknown as Window["Quaestor"];

    const api = installQuaestorRuntime(target);

    // Host overrides win, library surface is still available.
    expect(api.registerColumnRenderer).toBe(host.registerColumnRenderer);
    expect(api.widgetRegistry).toBe(widgetRegistry);
    expect(target.Quaestor).toBe(api);
  });
});
