import { describe, expect, it } from "vitest";
import {
  MAX_RELATION_PER_PAGE,
  clampRelationPerPage,
  hasNextRelationPage,
  relationQueryParams,
  relationQueryUrl,
} from "./relation-query";

describe("relation query", () => {
  it("always sends page and perPage, and q only when non-empty", () => {
    expect(relationQueryParams({ page: 2, perPage: 50 }).toString()).toBe("page=2&perPage=50");
    expect(relationQueryParams({ page: 1, perPage: 50, q: " tag " }).toString()).toBe("page=1&perPage=50&q=tag");
    expect(relationQueryParams({ page: 1, perPage: 50, q: "" }).toString()).toBe("page=1&perPage=50");
    expect(relationQueryParams(undefined).toString()).toBe("");
  });

  it("appends parameters to the relation URL", () => {
    expect(relationQueryUrl("/admin/todos/7/tags", { page: 2, perPage: 25, q: "a b" })).toBe(
      "/admin/todos/7/tags?page=2&perPage=25&q=a+b",
    );
    expect(relationQueryUrl("/admin/todos/7/tags", undefined)).toBe("/admin/todos/7/tags");
  });

  it("detects a successor page from a full page, since the response shape carries no total", () => {
    expect(hasNextRelationPage(Array.from({ length: 50 }), 50)).toBe(true);
    expect(hasNextRelationPage([1, 2], 50)).toBe(false);
    expect(hasNextRelationPage(undefined, 50)).toBe(false);
  });

  it("caps perPage at the server maximum so a full capped page still has a successor", () => {
    expect(MAX_RELATION_PER_PAGE).toBe(200);
    expect(clampRelationPerPage(500)).toBe(200);
    expect(clampRelationPerPage(0)).toBe(50);
    expect(clampRelationPerPage(undefined)).toBe(50);
    expect(relationQueryParams({ page: 1, perPage: 500 }).toString()).toBe("page=1&perPage=200");
    // The adapter returns at most 200 rows; comparing them to the requested 500
    // would hide the next page forever.
    expect(hasNextRelationPage(Array.from({ length: 200 }), 500)).toBe(true);
    expect(hasNextRelationPage(Array.from({ length: 199 }), 500)).toBe(false);
  });
});
