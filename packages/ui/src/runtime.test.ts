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

  it("runs customizers pushed after install", () => {
    const target = fakeWindow();
    const api = installQuaestorRuntime(target);
    const late = vi.fn((runtime) => {
      runtime.registerWidget("late", () => null);
    });

    target.QuaestorCustomizations!.push(late);

    expect(late).toHaveBeenCalledWith(api);
    expect(widgetRegistry.has("late")).toBe(true);
  });

  it("runs customizers assigned after install", () => {
    const target = fakeWindow();
    const api = installQuaestorRuntime(target);
    const late = vi.fn();

    target.QuaestorCustomizations = [late];

    expect(late).toHaveBeenCalledWith(api);
    expect(target.QuaestorCustomizations).toHaveLength(1);
    expect(target.QuaestorCustomizations![0]).toBe(late);
  });

  it("never runs the same customizer twice, even across installs", () => {
    const target = fakeWindow();
    const customizer = vi.fn();
    target.QuaestorCustomizations = [customizer];

    installQuaestorRuntime(target);
    installQuaestorRuntime(target);
    target.QuaestorCustomizations!.push(customizer);

    expect(customizer).toHaveBeenCalledTimes(1);
  });
});
