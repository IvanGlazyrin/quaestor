import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import type { NavigationGroup } from "@quaestor/spec";
import { CommandPalette, collectPaletteEntries } from "./CommandPalette";

const navigation: NavigationGroup[] = [
  {
    label: "Core",
    items: [
      {
        resource: "todos",
        label: "Todos",
        url: "/admin/todos",
        children: [
          { resource: "archive", label: "Archive", url: "/admin/todos/archive" },
          { resource: "empty", label: "No URL", url: "" },
        ],
      },
      { resource: "secret", label: "Secret", url: "/admin/secret", permission: "secret.view" },
    ],
  },
  { label: "Other", items: [{ resource: "x", label: "Xray", url: "/admin/x" }] },
];

function renderPalette(props: Partial<React.ComponentProps<typeof CommandPalette>> = {}) {
  const onOpenChange = vi.fn();
  const onNavigate = vi.fn();
  const view = render(
    <CommandPalette groups={navigation} open onOpenChange={onOpenChange} onNavigate={onNavigate} {...props} />,
  );
  return { ...view, onOpenChange, onNavigate };
}

describe("CommandPalette", () => {
  it("skips entries whose URL the user may not open when permissions are provided", () => {
    expect(collectPaletteEntries(navigation, new Set(["other.view"])).map((entry) => entry.url)).toEqual([
      "/admin/todos",
      "/admin/todos/archive",
      "/admin/x",
    ]);
  });

  it("collects navigable entries recursively, in order, and skips items without a URL", () => {
    expect(collectPaletteEntries(navigation).map((entry) => entry.url)).toEqual([
      "/admin/todos",
      "/admin/todos/archive",
      "/admin/secret",
      "/admin/x",
    ]);
    expect(collectPaletteEntries(navigation)[0]).toMatchObject({ label: "Todos", group: "Core" });
  });

  it("does not recurse infinitely on cyclic navigation", () => {
    const cyclic = {
      resource: "x",
      label: "Cycle",
      url: "/x",
      children: [],
    } as unknown as NavigationGroup["items"][number];
    cyclic.children = [cyclic];
    expect(collectPaletteEntries([{ label: "Loop", items: [cyclic] }]).map((entry) => entry.url)).toEqual(["/x"]);
  });

  it("opens with Ctrl+K or Meta+K and toggles closed while open", () => {
    const onOpenChange = vi.fn();
    const { rerender } = render(<CommandPalette groups={navigation} open={false} onOpenChange={onOpenChange} />);
    fireEvent.keyDown(document, { key: "k", ctrlKey: true });
    expect(onOpenChange).toHaveBeenCalledWith(true);
    fireEvent.keyDown(document, { key: "K", metaKey: true });
    expect(onOpenChange).toHaveBeenLastCalledWith(true);

    rerender(<CommandPalette groups={navigation} open onOpenChange={onOpenChange} />);
    fireEvent.keyDown(document, { key: "k", ctrlKey: true });
    expect(onOpenChange).toHaveBeenLastCalledWith(false);
  });

  it("ignores unrelated key presses", () => {
    const onOpenChange = vi.fn();
    render(<CommandPalette groups={navigation} open={false} onOpenChange={onOpenChange} />);
    fireEvent.keyDown(document, { key: "k" });
    fireEvent.keyDown(document, { key: "j", ctrlKey: true });
    expect(onOpenChange).not.toHaveBeenCalled();
  });

  it.each(["input", "textarea", "select", "contenteditable", "cm-editor", "prosemirror"])(
    "ignores Ctrl+K while the event target is an editable %s",
    (target) => {
      const onOpenChange = vi.fn();
      render(
        <>
          <CommandPalette groups={navigation} open={false} onOpenChange={onOpenChange} />
          <input data-testid="input" />
          <textarea data-testid="textarea" />
          <select data-testid="select" />
          <div data-testid="contenteditable" contentEditable />
          <div data-testid="cm-editor" className="cm-editor" />
          <div data-testid="prosemirror" className="ProseMirror" />
        </>,
      );
      fireEvent.keyDown(screen.getByTestId(target), { key: "k", ctrlKey: true });
      fireEvent.keyDown(screen.getByTestId(target), { key: "k", metaKey: true });
      expect(onOpenChange).not.toHaveBeenCalled();
    },
  );

  it("filters entries while typing and shows the empty state", () => {
    renderPalette();
    const input = screen.getByRole("combobox");
    fireEvent.change(input, { target: { value: "arch" } });
    expect(screen.getByText("Archive")).toBeInTheDocument();
    expect(screen.queryByText("Todos")).not.toBeInTheDocument();

    fireEvent.change(input, { target: { value: "zzz" } });
    expect(screen.getByText("Ничего не найдено.")).toBeInTheDocument();
  });

  it("navigates on item click and closes the palette", () => {
    const { onNavigate, onOpenChange } = renderPalette();
    fireEvent.click(screen.getByText("Archive"));
    expect(onNavigate).toHaveBeenCalledWith("/admin/todos/archive");
    expect(onOpenChange).toHaveBeenCalledWith(false);
  });

  it("navigates on Enter from the input", () => {
    const { onNavigate, onOpenChange } = renderPalette();
    const input = screen.getByRole("combobox");
    fireEvent.change(input, { target: { value: "xray" } });
    fireEvent.keyDown(input, { key: "Enter" });
    expect(onNavigate).toHaveBeenCalledWith("/admin/x");
    expect(onOpenChange).toHaveBeenCalledWith(false);
  });

  it("closes on Escape", () => {
    const { onOpenChange } = renderPalette();
    fireEvent.keyDown(screen.getByRole("dialog"), { key: "Escape" });
    expect(onOpenChange).toHaveBeenCalledWith(false);
  });
});
