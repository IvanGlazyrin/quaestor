import { describe, it, expect } from "vitest";
import { buildListParams, toggleSort, withParams } from "./list-query";

describe("buildListParams", () => {
  it("always includes page + perPage", () => {
    expect(buildListParams({ page: 2, perPage: 25, filters: {} })).toEqual({ page: "2", perPage: "25" });
  });

  it("includes sort/dir/search", () => {
    const p = buildListParams({ page: 1, perPage: 15, sort: "created_at", dir: "desc", search: "x", filters: {} });
    expect(p.sort).toBe("created_at");
    expect(p.dir).toBe("desc");
    expect(p.search).toBe("x");
  });

  it("serializes filters with filters[k], skipping empties", () => {
    const p = buildListParams({
      page: 1,
      perPage: 15,
      filters: { is_active: true, project_id: 3, q: "", skip: null, list: [1, 2] },
    });
    expect(p["filters[is_active]"]).toBe("1");
    expect(p["filters[project_id]"]).toBe("3");
    expect(p["filters[list]"]).toBe("1,2");
    expect(p["filters[q]"]).toBeUndefined();
    expect(p["filters[skip]"]).toBeUndefined();
  });

  it("serializes daterange objects as from|to", () => {
    const p = buildListParams({
      page: 1,
      perPage: 15,
      filters: { period: { from: "2024-01-01", to: "2024-01-31" }, open: { from: "", to: "" } },
    });
    expect(p["filters[period]"]).toBe("2024-01-01|2024-01-31");
    expect(p["filters[open]"]).toBeUndefined();
  });

  it("passes scalar daterange strings through unchanged", () => {
    const p = buildListParams({
      page: 1,
      perPage: 15,
      filters: { period: "2024-01-01|2024-01-31" },
    });
    expect(p["filters[period]"]).toBe("2024-01-01|2024-01-31");
  });

  it("keeps multi-value arrays comma-joined (not a date range)", () => {
    const p = buildListParams({ page: 1, perPage: 15, filters: { tags: ["a", "b"], empty: [] } });
    expect(p["filters[tags]"]).toBe("a,b");
    expect(p["filters[empty]"]).toBeUndefined();
  });
});

describe("toggleSort", () => {
  it("first click asc", () => {
    expect(toggleSort({}, "id")).toEqual({ sort: "id", dir: "asc" });
  });
  it("toggles asc -> desc -> asc", () => {
    expect(toggleSort({ sort: "id", dir: "asc" }, "id")).toEqual({ sort: "id", dir: "desc" });
    expect(toggleSort({ sort: "id", dir: "desc" }, "id")).toEqual({ sort: "id", dir: "asc" });
  });
  it("new field resets to asc", () => {
    expect(toggleSort({ sort: "id", dir: "desc" }, "name")).toEqual({ sort: "name", dir: "asc" });
  });
});

describe("withParams", () => {
  it("appends to existing query", () => {
    expect(withParams("/admin/todos?page=1", { sort: "id" })).toBe("/admin/todos?page=1&sort=id");
  });
  it("overwrites duplicates", () => {
    expect(withParams("/x?a=1", { a: "2" })).toBe("/x?a=2");
  });
});
