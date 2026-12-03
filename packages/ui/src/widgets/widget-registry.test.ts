import { describe, it, expect } from "vitest";
import { WidgetRegistry } from "./widget-registry";
import type { FieldSchema } from "@quaestor/spec";

const Dummy = () => null;

describe("WidgetRegistry", () => {
  it("register + get + has", () => {
    const r = new WidgetRegistry();
    r.register("text", Dummy);
    expect(r.has("text")).toBe(true);
    expect(r.get("text")).toBe(Dummy);
    expect(r.has("nope")).toBe(false);
  });

  it("registerCustomWidget + resolve custom type", () => {
    const r = new WidgetRegistry();
    r.register("custom", Dummy);
    const Custom = () => null;
    r.registerCustomWidget("money", Custom);
    const schema: FieldSchema = { type: "custom", widget: "money" };
    expect(r.resolve(schema)).toBe(Custom);
  });

  it("resolve falls back to type then custom", () => {
    const r = new WidgetRegistry();
    r.register("text", Dummy);
    expect(r.resolve({ type: "text" })).toBe(Dummy);
    r.register("custom", Dummy);
    expect(r.resolve({ type: "unknown-thing" })).toBe(Dummy);
  });

  it("list returns sorted names", () => {
    const r = new WidgetRegistry();
    r.register("text", Dummy).register("number", Dummy).register("select", Dummy);
    expect(r.list()).toEqual(["number", "select", "text"]);
  });
});
