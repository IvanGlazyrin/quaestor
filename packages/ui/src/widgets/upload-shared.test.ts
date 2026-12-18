import { describe, expect, it } from "vitest";
import { withResource } from "./upload-shared";

describe("withResource", () => {
  it("adds the resource to a bare url", () => {
    expect(withResource("/admin/upload", "todos")).toBe("/admin/upload?resource=todos");
  });

  it("keeps an existing query string", () => {
    expect(withResource("/admin/upload?disk=local", "todos")).toBe("/admin/upload?disk=local&resource=todos");
  });

  it("adds a top-level field so the adapter can enforce accept/maxSize", () => {
    expect(withResource("/admin/upload", "todos", "attachment")).toBe("/admin/upload?resource=todos&field=attachment");
  });

  it("drops nested field paths: the adapter cannot resolve them and would reject the upload", () => {
    expect(withResource("/admin/upload", "todos", "tags.0.file")).toBe("/admin/upload?resource=todos");
    expect(withResource("/admin/upload", "todos", "pivot[file]")).toBe("/admin/upload?resource=todos");
  });

  it("drops names the adapter's exact map lookup would never match", () => {
    expect(withResource("/admin/upload", "todos", "due-date")).toBe("/admin/upload?resource=todos");
    expect(withResource("/admin/upload", "todos", "поле")).toBe("/admin/upload?resource=todos");
  });

  it("does not add a field without a resource", () => {
    expect(withResource("/admin/upload", undefined, "attachment")).toBe("/admin/upload");
  });

  it("does not duplicate an already present resource", () => {
    expect(withResource("/admin/upload?resource=todos", "todos")).toBe("/admin/upload?resource=todos");
  });

  it("still adds the field when the url already carries the resource", () => {
    expect(withResource("/admin/upload?resource=todos", "todos", "attachment")).toBe(
      "/admin/upload?resource=todos&field=attachment",
    );
  });

  it("does not duplicate an already present field", () => {
    expect(withResource("/admin/upload?resource=todos&field=old", "todos", "attachment")).toBe(
      "/admin/upload?resource=todos&field=old",
    );
  });
});
