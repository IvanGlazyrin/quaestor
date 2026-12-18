import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import type { NavigationItem } from "@quaestor/spec";
import { I18nProvider } from "@/lib/i18n";
import { NavigationTree } from "./NavigationTree";
import { navigationItemId } from "./navigation";

const items: NavigationItem[] = [
  {
    resource: "todos",
    label: "Todos",
    url: "/todos",
    icon: "check-square",
    children: [
      {
        resource: "a",
        label: "Archive",
        url: "/todos/archive",
        iconUrl: "/archive.svg",
        children: [{ resource: "b", label: "2025", url: "/todos/archive/2025" }],
      },
    ],
  },
];

function renderTree(overrides: Partial<React.ComponentProps<typeof NavigationTree>> = {}) {
  return render(<NavigationTree items={items} currentUrl="" expanded={new Set()} onToggle={() => {}} {...overrides} />);
}

describe("NavigationTree", () => {
  it("renders a leaf + recursive branches + native links + icons", () => {
    const { container } = renderTree({ collapsible: false, currentUrl: "/todos/archive/2025" });
    expect(screen.getByRole("link", { name: "Todos" })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Archive" })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "2025" })).toHaveAttribute("href", "/todos/archive/2025");
    expect(screen.getByRole("link", { name: "2025" })).toHaveAttribute("aria-current", "page");
    expect(screen.queryByRole("menu")).not.toBeInTheDocument();
    expect(screen.queryByRole("menuitem")).not.toBeInTheDocument();
    expect(container.querySelectorAll("svg").length).toBeGreaterThan(0);
    expect(container.querySelector("img[src='/archive.svg']")).not.toBeNull();
    expect(screen.getByRole("link", { name: "Todos" })).toHaveClass("has-active");
  });

  it("matches current + `/` boundary for active while reserving aria-current for exact current page", () => {
    renderTree({
      items: [{ resource: "x", label: "X", url: "/admin/todos", children: [] }],
      currentUrl: "/admin/todos/1/edit",
      collapsible: false,
    });
    const link = screen.getByRole("link", { name: "X" });
    expect(link).toHaveClass("has-active");
    expect(link).not.toHaveAttribute("aria-current");
  });

  it("rejects `/admin/todosX` + `/admin/todos-old/1` + marks `/admin/todos/1` active", () => {
    const view = renderTree({
      items: [{ resource: "x", label: "X", url: "/admin/todos", children: [] }],
      currentUrl: "/admin/todosX",
      collapsible: false,
    });
    expect(screen.getByRole("link", { name: "X" })).not.toHaveClass("has-active");
    view.rerender(
      <NavigationTree
        items={[{ resource: "x", label: "X", url: "/admin/todos", children: [] }]}
        currentUrl="/admin/todos-old/1"
        expanded={new Set()}
        onToggle={() => {}}
        collapsible={false}
      />,
    );
    expect(screen.getByRole("link", { name: "X" })).not.toHaveClass("has-active");
    view.rerender(
      <NavigationTree
        items={[{ resource: "x", label: "X", url: "/admin/todos", children: [] }]}
        currentUrl="/admin/todos/1"
        expanded={new Set()}
        onToggle={() => {}}
        collapsible={false}
      />,
    );
    expect(screen.getByRole("link", { name: "X" })).toHaveClass("has-active");
  });

  it("marks only exact current links, not active ancestors, with aria-current", () => {
    renderTree({ collapsible: false, currentUrl: "/todos/archive/2025" });
    expect(screen.getByRole("link", { name: "Todos" })).not.toHaveAttribute("aria-current");
    expect(screen.getByRole("link", { name: "Archive" })).not.toHaveAttribute("aria-current");
    expect(screen.getByRole("link", { name: "2025" })).toHaveAttribute("aria-current", "page");
  });

  it("hides children when tree=false", () => {
    renderTree({ tree: false, collapsible: false, currentUrl: "/todos/archive/2025" });
    expect(screen.getByRole("link", { name: "Todos" })).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Archive" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /развернуть|свернуть/i })).not.toBeInTheDocument();
  });

  it("renders controlled expanded state and emits toggles instead of mutating props", () => {
    const root = items[0]!;
    const child = root.children![0]!;
    const onToggle = vi.fn();
    const rootId = navigationItemId(root, "0.0");
    const childId = navigationItemId(child, "0.0.0");
    const view = renderTree({ expanded: new Set([rootId]), onToggle, currentUrl: "" });

    expect(screen.getByRole("button", { name: "Свернуть Todos" })).toHaveAttribute("aria-expanded", "true");
    expect(screen.getByRole("link", { name: "Archive" })).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "2025" })).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Свернуть Todos" }));
    expect(onToggle).toHaveBeenCalledWith(rootId, false);
    expect(screen.getByRole("link", { name: "Archive" })).toBeInTheDocument(); // parent prop unchanged

    view.rerender(
      <NavigationTree
        items={items}
        currentUrl=""
        expanded={new Set([rootId, childId])}
        onToggle={onToggle}
        collapsible
        pathPrefix="0"
      />,
    );
    expect(screen.getByRole("link", { name: "2025" })).toBeInTheDocument();
  });

  it("does not render a chevron or empty list when all children are permission-denied", () => {
    renderTree({
      items: [
        {
          resource: "parent",
          label: "Parent",
          url: "/parent",
          children: [{ resource: "denied", label: "Denied", url: "/parent/denied", permission: "denied.view" }],
        },
      ],
      permissions: new Set(["other.view"]),
    });
    expect(screen.queryByRole("button", { name: /развернуть|свернуть/i })).not.toBeInTheDocument();
    expect(document.querySelector(".navigation-children")).toBeNull();
  });

  it("omits the chevron + forces expanded children when collapsible=false", () => {
    renderTree({ collapsible: false });
    expect(screen.queryByRole("button", { name: /развернуть|свернуть/i })).not.toBeInTheDocument();
    expect(screen.getByRole("link", { name: "2025" })).toBeInTheDocument();
  });

  it("renders empty + duplicate-label items safely and renders empty children as leaves", () => {
    const { rerender } = renderTree({ items: [] });
    expect(screen.queryByRole("link")).not.toBeInTheDocument();

    const duplicates: NavigationItem[] = [
      { resource: "a", label: "Same", url: "/a", children: [] },
      { resource: "b", label: "Same", url: "/a", children: [] },
      { resource: "c", label: "Same", url: "/c", children: [] },
    ];
    rerender(
      <NavigationTree items={duplicates} currentUrl="" expanded={new Set()} onToggle={() => {}} collapsible={false} />,
    );
    const sameLabelLinks = screen.getAllByRole("link", { name: "Same" });
    expect(sameLabelLinks).toHaveLength(3);
    expect(sameLabelLinks.map((link) => link.getAttribute("href"))).toEqual(["/a", "/a", "/c"]);
  });

  it("filters at the boundary: keeps permitted descendants under a denied parent", () => {
    const hidden = {
      resource: "hidden",
      label: "Hidden",
      url: "/root/hidden",
      hidden: true,
    } as unknown as NavigationItem;
    renderTree({
      items: [
        {
          resource: "root",
          label: "Root",
          url: "/root",
          permission: "root.view",
          children: [{ resource: "child", label: "Child", url: "/root/child", permission: "child.view" }, hidden],
        },
      ],
      permissions: new Set(["child.view"]),
      collapsible: false,
    });
    // Parent without permission stays as a label-only row; permitted child renders.
    expect(screen.getByText("Root")).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Root" })).not.toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Child" })).toBeInTheDocument();
    expect(screen.queryByText("Hidden")).not.toBeInTheDocument();
  });

  it("does not recurse infinitely when a child cycle is present", () => {
    const cyclic: NavigationItem = { resource: "x", label: "Cycle", url: "/x", children: [] };
    cyclic.children = [cyclic];
    expect(() => renderTree({ items: [cyclic], collapsible: false })).not.toThrow();
    expect(screen.getByRole("link", { name: "Cycle" })).toBeInTheDocument();
  });

  it("renders malformed + invalid recursive URLs without throwing; invalid runtime flags use safe defaults", () => {
    const invalid: NavigationItem[] = [
      { resource: "a", label: "A", url: "http://[", children: [{ resource: "b", label: "B", url: "http://%" }] },
      { resource: "c", label: "C", url: "https://exa mple.com" },
      { resource: "d", label: "D", url: null as never },
      { resource: "e", label: "E", url: "javascript:alert(1)" },
    ];
    expect(() => renderTree({ items: invalid, collapsible: false, tree: "bogus" as never })).not.toThrow();
    expect(screen.getByRole("link", { name: "A" })).toHaveAttribute("href", "/");
    expect(screen.getByRole("link", { name: "B" })).toHaveAttribute("href", "/");
    expect(screen.getByRole("link", { name: "D" })).toHaveAttribute("href", "/");
    expect(screen.getByRole("link", { name: "E" })).toHaveAttribute("href", "/");
  });

  it("uses Inertia for app routes and a plain anchor for external + non-http links", () => {
    const links: NavigationItem[] = [
      { resource: "internal", label: "Internal", url: "/admin/todos" },
      { resource: "external", label: "External", url: "https://example.com/docs" },
      { resource: "mail", label: "Mail", url: "mailto:team@example.com" },
    ];
    renderTree({ items: links });
    expect(screen.getByRole("link", { name: "Internal" })).not.toHaveAttribute("rel");
    expect(screen.getByRole("link", { name: "External" })).toHaveAttribute("rel", "noopener noreferrer");
    expect(screen.getByRole("link", { name: "Mail" })).toHaveAttribute("rel", "noopener noreferrer");
  });

  it("falls back to a Lucide icon when iconUrl is malformed", () => {
    const { container } = renderTree({
      items: [{ resource: "x", label: "X", url: "/x", icon: "check-square", iconUrl: "<svg onload=alert(1)>" }],
    });
    expect(container.querySelector("img")).toBeNull();
    expect(container.querySelector("svg")).not.toBeNull();
  });

  it("wires aria-controls only while a branch is expanded", () => {
    const root = items[0]!;
    renderTree({ currentUrl: "", expanded: new Set([navigationItemId(root, "0.0")]) });
    const expandedButton = screen.getByRole("button", { name: "Свернуть Todos" });
    expect(expandedButton).toHaveAttribute("aria-controls");
    const collapsedButton = screen.getByRole("button", { name: "Развернуть Archive" });
    expect(collapsedButton).not.toHaveAttribute("aria-controls");
  });

  it("localizes the expand/collapse labels under the en locale", () => {
    const rootId = navigationItemId(items[0]!, "0.0");
    const { container, rerender } = render(
      <I18nProvider locale="en">
        <NavigationTree items={items} currentUrl="" expanded={new Set()} onToggle={() => {}} />
      </I18nProvider>,
    );
    expect(screen.getByRole("button", { name: "Expand Todos" })).toBeInTheDocument();
    expect(container.textContent).not.toMatch(/[А-Яа-яЁё]/);

    rerender(
      <I18nProvider locale="en">
        <NavigationTree items={items} currentUrl="" expanded={new Set([rootId])} onToggle={() => {}} />
      </I18nProvider>,
    );
    expect(screen.getByRole("button", { name: "Collapse Todos" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Expand Archive" })).toBeInTheDocument();
  });

  it("filters denied leaves + subtrees at every depth when rendered standalone", () => {
    const raw: NavigationItem[] = [
      {
        resource: "root",
        label: "Root",
        url: "/root",
        children: [
          { resource: "denied", label: "Denied", url: "/root/denied", permission: "denied.view" },
          { resource: "allowed", label: "Allowed", url: "/root/allowed", permission: "allowed.view" },
        ],
      },
      { resource: "secret", label: "Secret", url: "/secret", permission: "secret.view" },
    ];
    renderTree({ items: raw, permissions: new Set(["allowed.view"]), collapsible: false });
    expect(screen.queryByRole("link", { name: "Denied" })).not.toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Secret" })).not.toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Allowed" })).toBeInTheDocument();
  });

  it("renders invalid + custom icons without throwing or injecting markup", () => {
    const unsafe: NavigationItem[] = [
      { resource: "x", label: "X", url: "/x", icon: "not-a-real-icon" },
      { resource: "y", label: "Y", url: "/y", iconUrl: "<svg onload=alert(1)>" },
      { resource: "z", label: "Z", url: "/z", iconUrl: "" },
    ];
    const { container } = renderTree({ items: unsafe });
    expect(container.querySelector("script")).toBeNull();
    expect(container.querySelector("svg[onload]")).toBeNull();
    expect(container.querySelector("img")).toBeNull(); // malformed iconUrl is rejected, never injected as markup
  });
});
