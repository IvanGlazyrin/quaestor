/**
 * Server error routing: an error key may only be claimed by a field that can
 * actually display it. A nested path belongs to a field only when that field
 * is a container (repeater/nestedform) rendering its children; otherwise the
 * message would be written into RHF under a key no renderer reads.
 */
import { describe, expect, it } from "vitest";
import { act, renderHook } from "@testing-library/react";
import { useForm } from "react-hook-form";
import { applyServerErrors, errorBelongsToField, splitServerErrors, syncServerErrors } from "./apply-server-errors";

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

describe("applyServerErrors", () => {
  function setup() {
    const { result } = renderHook(() => useForm<Record<string, unknown>>());
    return result.current;
  }

  it("does not overwrite a fresh client error at the same path", () => {
    const rhf = setup();
    act(() => rhf.setError("title", { type: "validate", message: "Клиентская" }));

    act(() => applyServerErrors(rhf, { title: "Серверная" }));

    expect(rhf.getFieldState("title").error).toMatchObject({ type: "validate", message: "Клиентская" });
  });

  it("updates an existing server error with a new server message", () => {
    const rhf = setup();
    act(() => rhf.setError("title", { type: "server", message: "Старая" }));

    act(() => applyServerErrors(rhf, { title: "Новая" }));

    expect(rhf.getFieldState("title").error).toMatchObject({ type: "server", message: "Новая" });
  });
});

describe("syncServerErrors", () => {
  function setup() {
    const { result } = renderHook(() => useForm<Record<string, unknown>>());
    return result.current;
  }

  it("clears stale server errors but keeps client validation errors", () => {
    const rhf = setup();
    act(() => {
      rhf.setError("server", { type: "server", message: "Серверная" });
      rhf.setError("client", { type: "validate", message: "Клиентская" });
    });

    let applied: string[] = [];
    act(() => {
      applied = syncServerErrors(rhf, {}, ["server", "client"]);
    });

    expect(rhf.getFieldState("server").error).toBeUndefined();
    expect(rhf.getFieldState("client").error?.message).toBe("Клиентская");
    expect(applied).toEqual([]);
  });

  it("keeps a client error that replaced the server error at the same path", () => {
    const rhf = setup();
    act(() => rhf.setError("title", { type: "server", message: "Серверная" }));
    act(() => rhf.setError("title", { type: "validate", message: "Клиентская" }));

    act(() => {
      syncServerErrors(rhf, {}, ["title"]);
    });

    expect(rhf.getFieldState("title").error).toMatchObject({ type: "validate", message: "Клиентская" });
  });

  it("clears an overlapping parent before applying a child path", () => {
    const rhf = setup();
    act(() => rhf.setError("items", { type: "server", message: "Старая" }));

    act(() => {
      syncServerErrors(rhf, { "items.0.title": "Новая" }, ["items"]);
    });

    // Clearing `items` after setting the child would have wiped it.
    expect(rhf.getFieldState("items.0.title").error?.message).toBe("Новая");
  });

  it("returns the applied keys for the next sync", () => {
    const rhf = setup();
    let applied: string[] = [];
    act(() => {
      applied = syncServerErrors(rhf, { a: "1", b: "2" });
    });
    expect(applied).toEqual(["a", "b"]);
    expect(rhf.getFieldState("a").error?.message).toBe("1");
    expect(rhf.getFieldState("b").error?.message).toBe("2");
  });

  it("is idempotent when the same errors are synced again", () => {
    const rhf = setup();
    let applied: string[] = [];
    act(() => {
      applied = syncServerErrors(rhf, { a: "1" }, applied);
    });
    act(() => {
      applied = syncServerErrors(rhf, { a: "1" }, applied);
    });
    expect(applied).toEqual(["a"]);
    expect(rhf.getFieldState("a").error).toMatchObject({ type: "server", message: "1" });
  });
});
