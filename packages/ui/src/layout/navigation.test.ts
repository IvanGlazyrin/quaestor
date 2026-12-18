import { describe, expect, it } from "vitest";
import type { NavigationGroup, NavigationItem } from "@quaestor/spec";
import {
  canSeeNavigation,
  declaredPermissions,
  filterNavigationGroups,
  isCurrent,
  isCurrentPage,
  isInternalHref,
  itemContainsCurrent,
  navigationItemId,
  normalizeNavigationConfig,
  safeAssetUrl,
  safeLinkHref,
  stripUrlSuffix,
} from "./navigation";

const nested = (permission?: string): NavigationItem => ({
  resource: "x",
  label: "X",
  url: "/admin/x",
  permission,
  children: [],
});

describe("navigation configuration", () => {
  it("uses safe defaults and rejects invalid runtime values", () => {
    expect(normalizeNavigationConfig()).toEqual({
      layout: "sidebar",
      side: "left",
      style: "classic",
      tree: true,
      collapsible: true,
    });
    expect(normalizeNavigationConfig({})).toEqual(normalizeNavigationConfig());
    expect(normalizeNavigationConfig({ layout: "bogus", side: "bogus", style: "bogus" } as never)).toMatchObject({
      layout: "sidebar",
      side: "left",
      style: "classic",
    });
  });

  it("preserves explicitly configured values, including false", () => {
    expect(
      normalizeNavigationConfig({
        layout: "top",
        side: "right",
        style: "modern",
        tree: false,
        collapsible: false,
      }),
    ).toEqual({ layout: "top", side: "right", style: "modern", tree: false, collapsible: false });
    expect(normalizeNavigationConfig({ style: "compact" })).toMatchObject({ style: "compact" });

    for (const invalid of [null, undefined, "false", "bogus", 0, 1, "", [], {}]) {
      expect(normalizeNavigationConfig({ tree: invalid, collapsible: invalid } as never)).toMatchObject({
        tree: true,
        collapsible: true,
      });
    }
    expect(normalizeNavigationConfig({ tree: false, collapsible: false })).toMatchObject({
      tree: false,
      collapsible: false,
    });
    expect(normalizeNavigationConfig({ tree: true, collapsible: true })).toMatchObject({
      tree: true,
      collapsible: true,
    });
  });
});

describe("safe link URLs", () => {
  it("falls back for malformed + invalid + unsafe runtime values", () => {
    for (const invalid of [
      null,
      undefined,
      "",
      "   ",
      1,
      false,
      {},
      [],
      "http://[",
      "http://%",
      "https://exa mple.com",
      "javascript:alert(1)",
      "vbscript:msgbox(1)",
      "data:text/html,<svg>",
    ]) {
      expect(safeLinkHref(invalid)).toBe("/");
    }
    expect(safeLinkHref("http://[")).toBe("/");
  });

  it("accepts safe relative + absolute URLs + query/hash", () => {
    expect(safeLinkHref("admin/todos")).toBe("admin/todos");
    expect(safeLinkHref("/admin/todos?x=1#y")).toBe("/admin/todos?x=1#y");
    expect(safeLinkHref("https://example.com/a")).toBe("https://example.com/a");
    expect(safeLinkHref("mailto:user@example.com")).toBe("mailto:user@example.com");
    expect(safeLinkHref("tel:+123")).toBe("tel:+123");
  });

  it("deliberately allows only web/mail/tel schemes and same-origin paths", () => {
    for (const rejected of [
      "file:///etc/passwd",
      "blob:https://example.com/x",
      "custom-app://open",
      "//cdn.example.com/a",
      "\\\\evil.example/x",
    ]) {
      expect(safeLinkHref(rejected), rejected).toBe("/");
    }
  });

  it("distinguishes internal Inertia hrefs from external + non-http schemes", () => {
    for (const internal of ["/admin/todos", "admin/todos", "?page=2", "#section", "", "/"]) {
      expect(isInternalHref(internal)).toBe(true);
    }
    for (const external of [
      "https://example.com/a",
      "//cdn.example.com/a",
      "mailto:user@example.com",
      "tel:+123",
      "ftp://example.com",
      "/\\evil.com",
      "\\evil.com",
      "\\/evil.com",
      "\\\\evil.com",
    ]) {
      expect(isInternalHref(external)).toBe(false);
    }
    expect(isInternalHref("/admin\\todos")).toBe(true);
  });

  it("rejects malformed image URLs while keeping valid assets", () => {
    for (const invalid of [
      null,
      undefined,
      "",
      "   ",
      "<svg onload=alert(1)>",
      "java\nscript:alert(1)",
      "javascript:alert(1)",
      "http://[",
      "/\\evil.com",
      "\\evil.com",
    ]) {
      expect(safeAssetUrl(invalid)).toBe("");
    }
    expect(safeAssetUrl("/logo.svg")).toBe("/logo.svg");
    expect(safeAssetUrl("https://cdn.example.com/logo.png")).toBe("https://cdn.example.com/logo.png");
  });
});

describe("navigation current-page matching", () => {
  it("matches only exact paths and child-path boundaries", () => {
    expect(isCurrentPage("/admin/todos", "/admin/todos")).toBe(true);
    expect(isCurrentPage("/admin/todos", "/admin/todos/1/edit")).toBe(false);
    expect(isCurrentPage("/admin/todos", "/admin/todosX")).toBe(false);
    expect(isCurrent("/admin/todos", "/admin/todos")).toBe(true);
    expect(isCurrent("/admin/todos", "/admin/todos/1/edit")).toBe(true);
    expect(isCurrent("/admin/todos", "/admin/todosX")).toBe(false);
    expect(isCurrent("/admin/todos", "/admin/todos-old/1")).toBe(false);
    expect(isCurrent("/admin/todos", "")).toBe(false);
    expect(isCurrent("/admin/todos", undefined)).toBe(false);
  });

  it("accepts query strings, hashes, trailing slashes and absolute URLs", () => {
    expect(stripUrlSuffix("/admin/todos?page=2#x")).toBe("/admin/todos");
    expect(isCurrent("/admin/todos?x=1", "/admin/todos#y")).toBe(true);
    expect(isCurrent("/admin/todos/", "/admin/todos/1")).toBe(true);
    expect(isCurrent("/admin/todos", "http://localhost:8000/admin/todos/1")).toBe(true);
  });

  it("marks the root item active only on the root page", () => {
    expect(isCurrent("/", "/")).toBe(true);
    expect(isCurrent("/", "/admin/todos")).toBe(false);
    expect(isCurrentPage("/", "/admin/todos")).toBe(false);
  });

  it("marks permitted active ancestors without false-positive prefixes", () => {
    const item: NavigationItem = {
      resource: "x",
      label: "X",
      url: "/admin/x",
      children: [{ resource: "y", label: "Y", url: "/admin/x/y" }],
    };
    expect(itemContainsCurrent(item, "/admin/x/y")).toBe(true);
    expect(itemContainsCurrent(item, "/admin/xy")).toBe(false);
    expect(itemContainsCurrent(item, "/admin/x/y", new Set(["unrelated"]))).toBe(true); // no permission on child
  });
});

describe("recursive permissions", () => {
  it("shows items with no permission and checks permissions when information is present", () => {
    const perms = new Set(["admin.x.view"]);
    expect(canSeeNavigation(nested(), perms)).toBe(true);
    expect(canSeeNavigation(nested("admin.x.view"), perms)).toBe(true);
    expect(canSeeNavigation(nested("admin.x.manage"), perms)).toBe(false);
    expect(canSeeNavigation(nested("admin.x.manage"))).toBe(true); // no info -> show
    expect(canSeeNavigation(nested("admin.x.manage"), new Set())).toBe(false); // explicitly none -> hide
  });

  it("distinguishes missing permission info from an explicitly empty set", () => {
    const groups: NavigationGroup[] = [{ label: "G", items: [nested("a"), nested()] }];
    // No info: keep everything, including gated items.
    expect(filterNavigationGroups(groups, undefined)[0]?.items.map((item) => item.permission)).toEqual([
      "a",
      undefined,
    ]);
    // Explicitly none: permission-gated items disappear, ungated ones stay.
    expect(filterNavigationGroups(groups, new Set())[0]?.items.map((item) => item.permission)).toEqual([undefined]);
    // Granted: only the matching key survives.
    expect(filterNavigationGroups(groups, new Set(["a"]))[0]?.items.map((item) => item.permission)).toEqual([
      "a",
      undefined,
    ]);
  });

  it("collects every declared permission so renderers can treat 'no info' as show-all", () => {
    const groups: NavigationGroup[] = [
      { label: "G", items: [{ ...nested("root.view"), children: [nested("child.view"), nested()] }] },
      { label: "Other", items: [nested("other.view")] },
    ];
    expect([...declaredPermissions(groups)].sort()).toEqual(["child.view", "other.view", "root.view"]);
    expect(declaredPermissions(undefined as never).size).toBe(0);
  });

  it("checks parent and child permissions independently at every depth", () => {
    const permissions = new Set(["child.view"]);
    const item: NavigationItem = {
      resource: "root",
      label: "Root",
      url: "/root",
      permission: "root.view",
      children: [
        { resource: "child", label: "Child", url: "/root/child", permission: "child.view" },
        { resource: "denied", label: "Denied", url: "/root/denied", permission: "denied.view" },
      ],
    };
    const filtered = filterNavigationGroups([{ label: "G", items: [item] }], permissions);
    expect(filtered[0]?.items[0]?.children?.map((child) => child.resource)).toEqual(["child"]);
  });

  it("keeps permitted descendants under an inaccessible parent but filters denied subtrees", () => {
    const permissions = new Set(["child.view"]);
    const item: NavigationItem = {
      resource: "root",
      label: "Root",
      url: "/root",
      permission: "root.view",
      children: [{ resource: "child", label: "Child", url: "/root/child", permission: "child.view" }],
    };
    const filtered = filterNavigationGroups([{ label: "G", items: [item] }], permissions);
    expect(filtered[0]?.items).toHaveLength(1);
    expect(filtered[0]?.items[0]?.children).toHaveLength(1);
  });

  it("filters recursively, removes empty groups, preserves empty children and metadata", () => {
    const groups: NavigationGroup[] = [
      { label: "", items: [nested("a"), nested("b")] },
      { label: "Empty", items: [] },
      { label: "Denied", items: [nested("missing")] },
    ];
    const filtered = filterNavigationGroups(groups, new Set(["a"]));
    expect(filtered).toHaveLength(1);
    expect(filtered[0]?.label).toBe("");
    expect(filtered[0]?.items[0]?.children).toEqual([]);
    expect(filtered[1]).toBeUndefined();

    const empty = filterNavigationGroups(
      [{ label: "G", items: [nested(), ...[]], icon: "check-square", iconUrl: "/i.svg", order: 2 }],
      new Set(),
    );
    expect(empty[0]).toMatchObject({ icon: "check-square", iconUrl: "/i.svg", order: 2 });
  });

  it("handles absent navigation safely", () => {
    expect(filterNavigationGroups([], new Set())).toEqual([]);
    expect(filterNavigationGroups(undefined as never, new Set())).toEqual([]);
  });
});

describe("stable item identity", () => {
  it("includes URL, label, resource, path and is not label-only", () => {
    const a: NavigationItem = { resource: "a", label: "Same", url: "/a" };
    const b: NavigationItem = { resource: "b", label: "Same", url: "/b" };
    expect(navigationItemId(a, "0.0")).not.toBe(navigationItemId(b, "0.1"));
    expect(navigationItemId(a, "0.0")).not.toBe(navigationItemId(a, "0.1"));
    expect(navigationItemId(a, "0.0")).not.toBe(navigationItemId({ ...a, label: "Other" }, "0.0"));
    expect(navigationItemId(a, "0.0")).not.toBe(navigationItemId({ ...a, url: "/other" }, "0.0"));
    expect(navigationItemId(a, "0.0")).toMatch(/^[a-zA-Z][a-zA-Z0-9_-]*$/);
  });
});
