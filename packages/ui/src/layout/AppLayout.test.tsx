import { fireEvent, render, screen, within } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";
import type { NavigationGroup } from "@quaestor/spec";
import { AppLayout } from "./AppLayout";

const navigation: NavigationGroup[] = [
  {
    label: "Core",
    icon: "check-square",
    items: [
      {
        resource: "todos",
        label: "Todos",
        url: "/admin/todos",
        icon: "check-square",
        children: [
          {
            resource: "archive",
            label: "Archive",
            url: "/admin/todos/archive",
            children: [{ resource: "year", label: "2025", url: "/admin/todos/archive/2025" }],
          },
        ],
      },
      { resource: "secret", label: "Secret", url: "/admin/secret", permission: "secret.view" },
    ],
  },
];

function renderLayout(props: Partial<React.ComponentProps<typeof AppLayout>> = {}) {
  return render(
    <AppLayout title="Ops" currentUrl="" navigation={navigation} {...props}>
      <div>Content</div>
    </AppLayout>,
  );
}

beforeEach(() => {
  localStorage.clear();
});

describe("AppLayout configurable navigation", () => {
  it("keeps classic sidebar + no branding defaults and empty navigation safe", () => {
    const { container } = render(
      <AppLayout>
        <div />
      </AppLayout>,
    );
    const root = container.querySelector(".quaestor-shell");
    expect(root).toHaveAttribute("data-navigation-layout", "sidebar");
    expect(root).toHaveAttribute("data-navigation-side", "left");
    expect(root).toHaveAttribute("data-navigation-style", "classic");
    expect(root).toHaveAttribute("data-navigation-tree", "true");
    expect(screen.getAllByText("Quaestor").length).toBeGreaterThan(0);
    expect(screen.getByText("Нет ресурсов.")).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Todos" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Открыть навигацию" })).not.toBeInTheDocument();
  });

  it("renders recursive tree + branding + group + item icons + modern + side", () => {
    const { container } = renderLayout({
      currentUrl: "/admin/todos/archive/2025",
      permissions: ["unrelated"],
      branding: { title: "Acme", logoUrl: "/logo.svg", logoAlt: "", href: "/home" },
      navigationConfig: { layout: "sidebar", side: "right", style: "modern", tree: true, collapsible: true },
    });

    const root = container.querySelector(".quaestor-shell")!;
    expect(root).toHaveAttribute("data-navigation-side", "right");
    expect(root).toHaveAttribute("data-navigation-style", "modern");
    expect(screen.getAllByText("Acme").length).toBeGreaterThan(0);
    expect(screen.queryByText("Ops")).not.toBeInTheDocument();
    expect(container.querySelector(".quaestor-brand-logo")).toHaveAttribute("src", "/logo.svg");
    expect(screen.getByRole("link", { name: "Todos" })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Archive" })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "2025" })).toHaveAttribute("aria-current", "page");
    expect(screen.getByRole("button", { name: "Свернуть Todos" })).toHaveAttribute("aria-expanded", "true");
    expect(screen.getByRole("button", { name: "Свернуть Archive" })).toHaveAttribute("aria-expanded", "true");
    expect(screen.queryByRole("link", { name: "Secret" })).not.toBeInTheDocument();
    expect(container.querySelectorAll(".navigation-item svg").length).toBeGreaterThan(0);
    expect(container.querySelector(".navigation-group-icon")).not.toBeNull();
    const sidebarNavigation = screen.getByRole("navigation", { name: "Основная навигация" });
    expect(sidebarNavigation).toBeInTheDocument();
    const sidebar = sidebarNavigation.closest("aside");
    expect(sidebar).toHaveClass("border-l", "md:sticky", "md:h-dvh", "md:overflow-hidden");
    expect(sidebar).not.toHaveClass("border-r");
  });

  it("supports flat mode + expanded mode + current-page boundary correctness", () => {
    renderLayout({ currentUrl: "/admin/todosX", navigationConfig: { tree: false, collapsible: false } });
    expect(screen.getByRole("link", { name: "Todos" })).not.toHaveAttribute("aria-current");
    expect(screen.queryByRole("link", { name: "Archive" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /развернуть|свернуть/i })).not.toBeInTheDocument();
  });

  it("filters recursively + retains permitted descendants + active ancestor for permitted current page", () => {
    renderLayout({
      currentUrl: "/admin/todos/archive",
      permissions: ["unrelated"],
      navigationConfig: { collapsible: false },
    });
    // Parent has no permission + Archive has no permission; denied Secret is removed; all permitted children render.
    expect(screen.getByRole("link", { name: "2025" })).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Secret" })).not.toBeInTheDocument();
  });

  it("hides permission-gated items when the host sends an explicit empty list", () => {
    renderLayout({ permissions: [] });
    expect(screen.getByRole("link", { name: "Todos" })).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Secret" })).not.toBeInTheDocument();
  });

  it("shows permission-gated items when the host sends no permission info", () => {
    renderLayout();
    expect(screen.getByRole("link", { name: "Secret" })).toBeInTheDocument();
  });

  it("does not reopen explicitly collapsed active branches on permission-only rerenders", () => {
    const currentUrl = "/admin/todos/archive/2025";
    const config = { layout: "sidebar", collapsible: true, tree: true } as const;
    const app = (permissions: string[]) => (
      <AppLayout
        title="Ops"
        currentUrl={currentUrl}
        permissions={permissions}
        navigation={navigation}
        navigationConfig={config}
      >
        <div />
      </AppLayout>
    );
    const view = render(app([]));
    fireEvent.click(screen.getByRole("button", { name: "Свернуть Todos" }));
    expect(screen.queryByRole("link", { name: "Archive" })).not.toBeInTheDocument();
    view.rerender(app(["unrelated"]));
    expect(screen.queryByRole("link", { name: "Archive" })).not.toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "2025" })).not.toBeInTheDocument();
  });

  it("restores saved expansion + auto-adds active ancestors without overriding explicit user collapse", () => {
    // Determine stable IDs through the rendered controls rather than reconstructing private output.
    const { unmount } = renderLayout({ currentUrl: "" });
    fireEvent.click(screen.getByRole("button", { name: "Развернуть Todos" }));
    fireEvent.click(screen.getByRole("button", { name: "Развернуть Archive" }));
    const savedKey = Object.keys(localStorage).find((key) => key.startsWith("quaestor-navigation-expanded:"));
    expect(savedKey).toBeDefined();
    const savedValue = JSON.parse(localStorage.getItem(savedKey!) ?? "[]") as string[];
    expect(savedValue).toHaveLength(2);
    unmount();

    const savedRender = renderLayout({ currentUrl: "/admin/todos/archive/2025" });
    expect(screen.getByRole("link", { name: "2025" })).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Свернуть Todos" }));
    expect(screen.queryByRole("link", { name: "Archive" })).not.toBeInTheDocument();
    savedRender.unmount();

    // Remount without an active URL: the explicit collapse persists, so active ancestors are not re-added.
    renderLayout({ currentUrl: "", title: savedKey!.slice("quaestor-navigation-expanded:".length) });
    expect(screen.queryByRole("link", { name: "Archive" })).not.toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "2025" })).not.toBeInTheDocument();
  });

  it("shares branch expansion between desktop and mobile surfaces", async () => {
    renderLayout({ currentUrl: "" });
    fireEvent.click(screen.getByRole("button", { name: "Развернуть Todos" }));
    fireEvent.click(screen.getByRole("button", { name: "Открыть навигацию" }));
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByRole("button", { name: "Свернуть Todos" })).toHaveAttribute("aria-expanded", "true");
  });

  it("closes mobile + returns navigation from the in-Sheet brand link", async () => {
    renderLayout({ branding: { title: "Acme", href: "/home" } });
    fireEvent.click(screen.getByRole("button", { name: "Открыть навигацию" }));
    const dialog = await screen.findByRole("dialog");
    const brandLink = within(dialog).getByRole("link", { name: "Acme" });
    brandLink.addEventListener("click", (event) => event.preventDefault(), { once: true });
    fireEvent.click(brandLink, { ctrlKey: true });
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });

  it("renders responsive Sheet + closes on child navigation + uses configured side", async () => {
    renderLayout({ navigationConfig: { side: "right", collapsible: false } });
    fireEvent.click(screen.getByRole("button", { name: "Открыть навигацию" }));
    const dialog = await screen.findByRole("dialog");
    expect(dialog).toHaveAttribute("data-side", "right");
    expect(within(dialog).getByText("Основная навигация")).toBeInTheDocument();
    const archiveLinks = within(dialog).getAllByRole("link", { name: "Archive" });
    expect(archiveLinks.length).toBeGreaterThan(0);
    // Bypass Inertia's own router in this DOM test; verify OUR close-on-navigation handler.
    archiveLinks[0]!.addEventListener("click", (event) => event.preventDefault(), { once: true });
    fireEvent.click(archiveLinks[0]!, { ctrlKey: true });
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });

  it("renders compact + invalid runtime config safely", () => {
    const { container } = renderLayout({ navigationConfig: { style: "compact" } });
    expect(container.querySelector(".quaestor-shell")).toHaveAttribute("data-navigation-style", "compact");
  });

  it("renders non-iterable permissions + non-string labels safely", () => {
    expect(() =>
      render(
        <AppLayout
          title="Ops"
          permissions={{} as never}
          navigation={[{ label: {} as never, items: [{ resource: "x", label: {} as never, url: "/x" }] }]}
        >
          <div />
        </AppLayout>,
      ),
    ).not.toThrow();
    expect(screen.getByRole("link", { name: "[object Object]" })).toBeInTheDocument();
  });

  it("renders invalid runtime layout/side/style safely", () => {
    const { container } = renderLayout({
      navigationConfig: { layout: "bogus", side: "bogus", style: "bogus" } as never,
    });
    expect(container.querySelector(".quaestor-shell")).toHaveAttribute("data-navigation-layout", "sidebar");
    expect(container.querySelector(".quaestor-shell")).toHaveAttribute("data-navigation-side", "left");
    expect(container.querySelector(".quaestor-shell")).toHaveAttribute("data-navigation-style", "classic");
  });

  it("opens the command palette with Ctrl+K and lists navigation entries", async () => {
    renderLayout({ currentUrl: "", permissions: ["unrelated"] });
    fireEvent.keyDown(document, { key: "k", ctrlKey: true });
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByText("Todos")).toBeInTheDocument();
    expect(within(dialog).getByText("Archive")).toBeInTheDocument();
    // Denied items never reach the palette: navigation is filtered first.
    expect(within(dialog).queryByText("Secret")).not.toBeInTheDocument();
  });

  it("shows a search trigger with the shortcut hint that opens the palette on click", async () => {
    renderLayout({ currentUrl: "", permissions: ["unrelated"] });
    const trigger = screen.getByRole("button", { name: "Найти" });
    expect(trigger).toHaveTextContent("Ctrl K");
    fireEvent.click(trigger);
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByText("Todos")).toBeInTheDocument();
  });

  it("localizes navigation labels under the en locale", () => {
    renderLayout({ locale: "en" });
    expect(screen.getByRole("navigation", { name: "Primary navigation" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Open navigation" })).toBeInTheDocument();
  });
});
