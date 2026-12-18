import { fireEvent, render, screen, within } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";
import type { NavigationGroup } from "@quaestor/spec";
import { AppLayout } from "./AppLayout";

const nestedNavigation: NavigationGroup[] = [
  {
    label: "Core",
    icon: "check-square",
    items: [
      {
        resource: "todos",
        label: "Todos",
        url: "/admin/todos",
        children: [{ resource: "archive", label: "Archive", url: "/admin/todos/archive" }],
      },
    ],
  },
];

function renderTop(props: Partial<React.ComponentProps<typeof AppLayout>> = {}, navigation = nestedNavigation) {
  return render(
    <AppLayout
      title="Ops"
      navigation={navigation}
      currentUrl=""
      navigationConfig={{ layout: "top", side: "right", style: "modern", tree: true, collapsible: true }}
      {...props}
    >
      <div>Content</div>
    </AppLayout>,
  );
}

describe("AppLayout top navigation", () => {
  beforeEach(() => {
    localStorage.clear();
  });

  it("renders sticky horizontal top + branding + groups + nested popover + active + side data + style", async () => {
    const { container } = renderTop({
      currentUrl: "/admin/todos/archive",
      branding: { title: "Acme", logoUrl: "/logo.svg", href: "/home" },
    });
    const root = container.querySelector(".quaestor-shell")!;
    expect(root).toHaveAttribute("data-navigation-layout", "top");
    expect(root).toHaveAttribute("data-navigation-side", "right");
    expect(root).toHaveAttribute("data-navigation-style", "modern");
    expect(container.querySelector(".quaestor-top")).not.toBeNull();
    expect(container.querySelector(".quaestor-top")).toHaveClass("sticky", "top-0");
    expect(container.querySelector(".quaestor-top-nav")).toHaveClass("md:flex");
    expect(container.querySelector(".quaestor-brand-logo")).toHaveAttribute("src", "/logo.svg");
    expect(container.querySelector("aside")).toBeNull();
    expect(screen.getAllByText("Acme").length).toBeGreaterThan(0);

    const core = screen.getByRole("button", { name: "Core" });
    expect(core).toHaveAttribute("aria-expanded", "false");
    expect(core).toHaveClass("bg-accent");
    fireEvent.click(core);
    expect(core).toHaveAttribute("aria-expanded", "true");
    const popover = await screen.findByRole("dialog");
    expect(within(popover).getByRole("link", { name: "Todos" })).toBeInTheDocument();
    const archive = within(popover).getByRole("link", { name: "Archive" });
    expect(archive).toHaveAttribute("aria-current", "page");
    // Prevent jsdom navigation; verify our close handler receives the native link click.
    archive.addEventListener("click", (event) => event.preventDefault(), { once: true });
    fireEvent.click(archive, { ctrlKey: true });
  });

  it("renders top-level leaves directly + flat nested rendering + no children safety", () => {
    renderTop(
      { navigationConfig: { layout: "top", tree: false } },
      [{ label: "", items: [{ resource: "home", label: "Home", url: "/", icon: "check-square", children: [] }] }],
    );
    expect(screen.getByRole("link", { name: "Home" })).toHaveAttribute("href", "/");
    expect(screen.queryByRole("button", { name: /развернуть|свернуть/i })).not.toBeInTheDocument();
  });

  it("closes Popover after item + branch navigation", async () => {
    renderTop();
    let popover = await (async () => {
      fireEvent.click(screen.getByRole("button", { name: "Core" }));
      return screen.findByRole("dialog");
    })();
    const todos = within(popover).getByRole("link", { name: "Todos" });
    todos.addEventListener("click", (event) => event.preventDefault(), { once: true });
    fireEvent.click(todos, { ctrlKey: true });
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Core" }));
    popover = await screen.findByRole("dialog");
    fireEvent.click(within(popover).getByRole("button", { name: "Развернуть Todos" }));
    const archive = within(popover).getByRole("link", { name: "Archive" });
    archive.addEventListener("click", (event) => event.preventDefault(), { once: true });
    fireEvent.click(archive, { ctrlKey: true });
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });

  it("never links a permission-denied parent through the single-item shortcut", () => {
    renderTop(
      { permissions: ["child.view"], navigationConfig: { layout: "top", tree: false, collapsible: false } },
      [
        {
          label: "",
          items: [
            {
              resource: "parent",
              label: "Parent",
              url: "/admin/parent",
              permission: "parent.view",
              children: [{ resource: "child", label: "Child", url: "/admin/parent/child", permission: "child.view" }],
            },
          ],
        },
      ],
    );
    expect(screen.queryByRole("link", { name: "Parent" })).not.toBeInTheDocument();
    expect(screen.getAllByText("Parent").length).toBeGreaterThan(0);
  });

  it("preserves single-leaf group label + icon + iconUrl + tree disabled", async () => {
    renderTop(
      { navigationConfig: { layout: "top", tree: false, collapsible: false } },
      [{ label: "Core", iconUrl: "/folder.svg", items: [{ resource: "home", label: "Home", url: "/home", children: [] }] }],
    );
    const trigger = screen.getByRole("button", { name: "Core" });
    expect(trigger).toBeInTheDocument();
    expect(trigger.querySelector("img[src='/folder.svg']")).not.toBeNull();
    expect(screen.queryByRole("link", { name: "Home" })).not.toBeInTheDocument(); // group trigger is not a direct Home link
    fireEvent.click(trigger);
    const popover = await screen.findByRole("dialog");
    expect(within(popover).getByRole("link", { name: "Home" })).toBeInTheDocument();
  });

  it("renders disabled tree + empty + invalid runtime layout safely", () => {
    renderTop(
      { navigationConfig: { layout: "top", tree: false, collapsible: false } },
      [{ label: "", items: [{ resource: "todos", label: "Todos", url: "/admin/todos", children: [] }] }],
    );
    expect(screen.getByRole("link", { name: "Todos" })).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Archive" })).not.toBeInTheDocument();
    expect(document.querySelector(".quaestor-shell")).toHaveAttribute("data-navigation-layout", "top");

    renderTop({ navigationConfig: { layout: "top" } }, []);
    expect(screen.getAllByText("Нет ресурсов.").length).toBeGreaterThan(0);

    const invalid = renderTop({ navigationConfig: { layout: "bogus" } as never });
    expect(invalid.container.querySelector(".quaestor-shell")).toHaveAttribute("data-navigation-layout", "sidebar");
  });

  it("renders responsive drawer in top + mobile + closes on navigation", async () => {
    renderTop({ navigationConfig: { layout: "top", side: "left" } });
    fireEvent.click(screen.getByRole("button", { name: "Открыть навигацию" }));
    const dialog = await screen.findByRole("dialog");
    expect(dialog).toHaveAttribute("data-side", "left"); // layout top + side omitted -> left
    const links = within(dialog).getAllByRole("link", { name: "Todos" });
    links[0]!.addEventListener("click", (event) => event.preventDefault(), { once: true });
    fireEvent.click(links[0]!, { ctrlKey: true });
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });

  it("localizes navigation aria-labels under the en locale", async () => {
    renderTop({ locale: "en" });
    expect(screen.getByRole("navigation", { name: "Primary navigation" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Open navigation" })).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Core" }));
    const popover = await screen.findByRole("dialog");
    expect(within(popover).getByRole("button", { name: "Expand Todos" })).toBeInTheDocument();
    expect(popover.textContent).not.toMatch(/[А-Яа-яЁё]/);
  });
});
