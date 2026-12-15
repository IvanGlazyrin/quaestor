import { describe, it, expect } from "vitest";
import { ColumnRendererRegistry } from "./column-renderer-registry";

const text = () => null;
const link = () => null;

describe("ColumnRendererRegistry", () => {
  it("register + get + has", () => {
    const r = new ColumnRendererRegistry();
    r.register("text", text);
    expect(r.has("text")).toBe(true);
    expect(r.get("text")).toBe(text);
    expect(r.has("nope")).toBe(false);
    expect(r.get("nope")).toBeUndefined();
  });

  it("registerCustomRenderer is an alias for register", () => {
    const r = new ColumnRendererRegistry();
    r.registerCustomRenderer("dot", text);
    expect(r.get("dot")).toBe(text);
  });

  it("unregister removes a renderer", () => {
    const r = new ColumnRendererRegistry();
    r.register("text", text);
    expect(r.unregister("text")).toBe(r);
    expect(r.has("text")).toBe(false);
    expect(r.list()).toEqual([]);
  });

  it("list returns sorted names", () => {
    const r = new ColumnRendererRegistry();
    r.register("text", text).register("link", link).register("badge", text);
    expect(r.list()).toEqual(["badge", "link", "text"]);
  });

  it("resolve prefers column.renderer over column.type", () => {
    const r = new ColumnRendererRegistry();
    r.register("text", text).register("link", link);
    expect(r.resolve({ name: "site", type: "text", renderer: "link" })).toBe(link);
    expect(r.resolve({ name: "title", type: "text" })).toBe(text);
    // No type -> "text" default.
    expect(r.resolve({ name: "body" })).toBe(text);
    // Unknown names resolve to undefined; renderCell falls back to its switch.
    expect(r.resolve({ name: "other", type: "nope" })).toBeUndefined();
    expect(r.resolve({ name: "other", type: "text", renderer: "missing" })).toBeUndefined();
  });
});
