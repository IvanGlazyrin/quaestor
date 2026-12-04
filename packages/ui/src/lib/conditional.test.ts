import { describe, it, expect } from "vitest";
import { isFieldVisible, isFieldEnabled, evalCondition, getterFrom } from "./conditional";
import type { FieldSchema } from "@quaestor/spec";

const base: FieldSchema = { type: "text" };

describe("evalCondition", () => {
  it("checked / unchecked", () => {
    expect(evalCondition("checked", true)).toBe(true);
    expect(evalCondition("checked", false)).toBe(false);
    expect(evalCondition("unchecked", false)).toBe(true);
    expect(evalCondition("checked", "1")).toBe(true);
  });

  it("empty / notEmpty", () => {
    expect(evalCondition("empty", "")).toBe(true);
    expect(evalCondition("empty", null)).toBe(true);
    expect(evalCondition("notEmpty", "x")).toBe(true);
    expect(evalCondition("notEmpty", [])).toBe(false);
  });

  it("value[a,b] membership", () => {
    expect(evalCondition("value[admin,editor]", "admin")).toBe(true);
    expect(evalCondition("value[admin,editor]", "guest")).toBe(false);
  });

  it("regex", () => {
    expect(evalCondition("regex[/^foo/]", "foobar")).toBe(true);
    expect(evalCondition("regex[/^foo/]", "bar")).toBe(false);
  });
});

describe("isFieldVisible", () => {
  it("hidden flag hides", () => {
    expect(isFieldVisible({ ...base, hidden: true }, () => true)).toBe(false);
  });

  it("dependsOn shows only when referenced field truthy", () => {
    const schema: FieldSchema = { ...base, dependsOn: "is_active" };
    expect(isFieldVisible(schema, (n) => (n === "is_active" ? true : undefined))).toBe(true);
    expect(isFieldVisible(schema, (n) => (n === "is_active" ? false : undefined))).toBe(false);
  });

  it("dependsOn with array requires all truthy", () => {
    const schema: FieldSchema = { ...base, dependsOn: ["a", "b"] };
    expect(isFieldVisible(schema, () => true)).toBe(true);
    expect(isFieldVisible(schema, (n) => n === "a")).toBe(false);
  });

  it("trigger show/hide", () => {
    const show: FieldSchema = { ...base, trigger: { action: "show", field: "type", condition: "value[pro]" } };
    expect(isFieldVisible(show, (n) => (n === "type" ? "pro" : undefined))).toBe(true);
    expect(isFieldVisible(show, (n) => (n === "type" ? "free" : undefined))).toBe(false);

    const hide: FieldSchema = { ...base, trigger: { action: "hide", field: "type", condition: "value[pro]" } };
    expect(isFieldVisible(hide, (n) => (n === "type" ? "pro" : undefined))).toBe(false);
    expect(isFieldVisible(hide, (n) => (n === "type" ? "free" : undefined))).toBe(true);
  });
});

describe("isFieldEnabled", () => {
  it("disabled/readonly disable", () => {
    expect(isFieldEnabled({ ...base, disabled: true }, () => true)).toBe(false);
    expect(isFieldEnabled({ ...base, readonly: true }, () => true)).toBe(false);
  });

  it("trigger enable/disable", () => {
    const schema: FieldSchema = { ...base, trigger: { action: "disable", field: "locked", condition: "checked" } };
    expect(isFieldEnabled(schema, (n) => (n === "locked" ? true : undefined))).toBe(false);
    expect(isFieldEnabled(schema, (n) => (n === "locked" ? false : undefined))).toBe(true);
  });
});

describe("getterFrom", () => {
  it("resolves dot paths", () => {
    const get = getterFrom({ project: { name: "A" }, x: 1 });
    expect(get("project.name")).toBe("A");
    expect(get("x")).toBe(1);
  });
});
