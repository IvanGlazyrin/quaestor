/**
 * Server error routing: an error key may only be claimed by a field that can
 * actually display it. A nested path belongs to a field only when that field
 * is a container (repeater/nestedform) rendering its children; otherwise the
 * message would be written into RHF under a key no renderer reads.
 */
import { describe, expect, it } from "vitest";
import { errorBelongsToField, splitServerErrors } from "./apply-server-errors";

describe("errorBelongsToField", () => {
  it("matches exact keys for any field", () => {
    expect(errorBelongsToField("title", "title")).toBe(true);
    expect(errorBelongsToField("title", "other")).toBe(false);
  });

  it("matches nested keys in both directions for container fields", () => {
    expect(errorBelongsToField("items.0.title", { name: "items", container: true })).toBe(true);
    expect(errorBelongsToField("items", { name: "items.0.title", container: true })).toBe(true);
  });

  it("does not bind a parent key to a dotted non-container field", () => {
    // FieldRenderer for `a.b` reads errors.a.b; the error under `a` would be a
    // nested object there and extractMessage cannot read it.
    expect(errorBelongsToField("a", { name: "a.b" })).toBe(false);
  });

  it("does not bind a nested key to a non-container field", () => {
    expect(errorBelongsToField("a.b.c", { name: "a.b" })).toBe(false);
  });

  it("keeps plain string field names exact-match only", () => {
    expect(errorBelongsToField("a.b", "a.b")).toBe(true);
    expect(errorBelongsToField("a", "a.b")).toBe(false);
  });
});

describe("splitServerErrors", () => {
  it("keeps a parent-key error in the summary when the field is not a container", () => {
    const { fieldErrors, summary } = splitServerErrors({ a: "Ошибка" }, ["a.b"]);
    expect(fieldErrors).toEqual({});
    expect(summary).toEqual([{ field: "a", message: "Ошибка" }]);
  });

  it("routes nested container errors to the field", () => {
    const { fieldErrors, summary } = splitServerErrors({ "items.0.title": "Нужен заголовок" }, [
      { name: "items", container: true },
    ]);
    expect(fieldErrors).toEqual({ "items.0.title": "Нужен заголовок" });
    expect(summary).toEqual([]);
  });

  it("keeps summary errors for keys nobody renders", () => {
    const { fieldErrors, summary } = splitServerErrors({ message: "Общая ошибка" }, [{ name: "title" }]);
    expect(fieldErrors).toEqual({});
    expect(summary).toEqual([{ field: "message", message: "Общая ошибка" }]);
  });
});
