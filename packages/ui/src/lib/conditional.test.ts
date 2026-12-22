import { describe, it, expect } from "vitest";
import {
  isFieldVisible,
  isFieldEnabled,
  evalCondition,
  getterFrom,
  matchesConditions,
  type ConditionsValue,
} from "./conditional";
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

describe("matchesConditions", () => {
  const record = { is_active: 1, status: "open", title: "Hi", nested: { flag: true } };

  it("treats absent or empty conditions as satisfied", () => {
    for (const conditions of [undefined, null, "", [], {}] as ConditionsValue[]) {
      expect(matchesConditions(conditions, getterFrom(record))).toBe(true);
    }
  });

  it("field[value] membership, including several values", () => {
    expect(matchesConditions("is_active[1]", getterFrom(record))).toBe(true);
    expect(matchesConditions("status[open,done]", getterFrom(record))).toBe(true);
    expect(matchesConditions("status[closed,done]", getterFrom(record))).toBe(false);
    expect(matchesConditions("nested.flag[1]", getterFrom(record))).toBe(true);
    expect(matchesConditions({ "nested.flag": true }, getterFrom(record))).toBe(true);
  });

  it("a bare field name checks truthiness", () => {
    expect(matchesConditions("title", getterFrom(record))).toBe(true);
    expect(matchesConditions("is_active", getterFrom(record))).toBe(true);
    expect(matchesConditions("is_active", getterFrom({ is_active: 0 }))).toBe(false);
  });

  it("an unknown bare name is opaque (a named scope), so it stays visible", () => {
    expect(matchesConditions("isActive", getterFrom(record))).toBe(true);
  });

  it("map conditions require every entry", () => {
    expect(matchesConditions({ is_active: 1, status: "open" }, getterFrom(record))).toBe(true);
    expect(matchesConditions({ is_active: 0 }, getterFrom(record))).toBe(false);
    expect(matchesConditions({ status: ["open", "done"] }, getterFrom(record))).toBe(true);
    expect(matchesConditions({ status: ["done"] }, getterFrom(record))).toBe(false);
    // October compares form/filter values as strings: true == 1.
    expect(matchesConditions({ is_active: true }, getterFrom(record))).toBe(true);
  });

  it("array conditions are ANDed", () => {
    expect(matchesConditions(["is_active[1]", { status: "open" }], getterFrom(record))).toBe(true);
    expect(matchesConditions(["is_active[1]", { status: "done" }], getterFrom(record))).toBe(false);
  });

  it("evaluates October keywords against the subject", () => {
    expect(matchesConditions("checked", getterFrom({}), true)).toBe(true);
    expect(matchesConditions("checked", getterFrom({}), false)).toBe(false);
    expect(matchesConditions("empty", getterFrom({}), "")).toBe(true);
    expect(matchesConditions("notEmpty", getterFrom({}), "x")).toBe(true);
    expect(matchesConditions("value[done]", getterFrom({}), "done")).toBe(true);
    expect(matchesConditions("value[done]", getterFrom({}), "open")).toBe(false);
  });

  it("leaves SQL fragments opaque (satisfied) - the UI never parses SQL", () => {
    expect(matchesConditions("region_id in (:filtered)", getterFrom({ region_id: 5 }))).toBe(true);
    expect(matchesConditions("active <> 1", getterFrom({ active: 1 }))).toBe(true);
    expect(matchesConditions("CASE :filtered WHEN 'expired' THEN 1 END", getterFrom({}))).toBe(true);
  });
});
