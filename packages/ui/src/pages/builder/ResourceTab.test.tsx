import { fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { ResourceSchema } from "@quaestor/spec";
import { ResourceTab } from "./ResourceTab";

const res: ResourceSchema = { resource: "todos", table: "todos", label: "Todos" };

function renderTab() {
  return render(
    <ResourceTab
      api="/admin/builder"
      widgetTypes={["text"]}
      res={res}
      setRes={() => {}}
      onSave={async () => {}}
      saving={false}
      savedCrudUrl={null}
    />,
  );
}

function stubViewport(matches: boolean) {
  vi.spyOn(window, "matchMedia").mockImplementation(
    (query: string) =>
      ({
        matches,
        media: query,
        onchange: null,
        addEventListener: () => {},
        removeEventListener: () => {},
        addListener: () => {},
        removeListener: () => {},
        dispatchEvent: () => false,
      }) as unknown as MediaQueryList,
  );
}

describe("ResourceTab layout", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("stacks editor and preview without a resize handle on narrow viewports", () => {
    stubViewport(false);
    renderTab();
    expect(screen.getByText("Ресурс")).toBeInTheDocument();
    expect(screen.getByText("Превью списка")).toBeInTheDocument();
    expect(document.querySelector('[data-slot="resizable-handle"]')).toBeNull();
  });

  it("splits editor and preview into resizable panes on wide viewports", () => {
    stubViewport(true);
    renderTab();
    expect(document.querySelector('[data-slot="resizable-panel-group"]')).not.toBeNull();
    expect(document.querySelector('[data-slot="resizable-handle"]')).not.toBeNull();
    expect(screen.getByText("Ресурс")).toBeInTheDocument();
    expect(screen.getByText("Превью списка")).toBeInTheDocument();
  });

  it("opens preview list targets in a new tab instead of leaving the Builder", () => {
    stubViewport(false);
    const open = vi.spyOn(window, "open").mockReturnValue(null);
    renderTab();
    // The list preview's Create button is the first "Создать" action on the page.
    fireEvent.click(screen.getAllByRole("button", { name: /Создать/ })[0]!);
    expect(open).toHaveBeenCalledWith("/admin/todos/create", "_blank", "noopener,noreferrer");
  });
});
