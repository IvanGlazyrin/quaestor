import { describe, expect, it } from "vitest";
import type { FormSchema } from "@quaestor/spec";
import {
  buildDefaults,
  defaultFieldValue,
  dependencyCandidates,
  fieldDependencyPaths,
  makeResolver,
} from "./form-schema";
import { translate, type TranslationParams } from "@/lib/i18n";

describe("defaultFieldValue", () => {
  it("prefers the schema default for every widget type", () => {
    expect(defaultFieldValue({ type: "text", default: "x" })).toBe("x");
    expect(defaultFieldValue({ type: "number", default: 7 })).toBe(7);
    expect(defaultFieldValue({ type: "switch", default: true })).toBe(true);
    expect(defaultFieldValue({ type: "repeater", default: [{ a: 1 }] })).toEqual([{ a: 1 }]);
  });

  it("uses the widget's empty value when no default is given", () => {
    expect(defaultFieldValue({ type: "text" })).toBe("");
    expect(defaultFieldValue({ type: "date" })).toBe("");
    expect(defaultFieldValue({ type: "number" })).toBeNull();
    expect(defaultFieldValue({ type: "switch" })).toBe(false);
    expect(defaultFieldValue({ type: "checkbox" })).toBe(false);
    expect(defaultFieldValue({ type: "repeater" })).toEqual([]);
    expect(defaultFieldValue({ type: "nestedform" })).toEqual({});
  });
});

describe("buildDefaults", () => {
  it("prefers record values, then schema defaults, then the widget empty value", () => {
    const form: FormSchema = {
      fields: {
        title: { type: "text" },
        qty: { type: "number" },
        active: { type: "switch" },
        tags: { type: "repeater" },
        address: { type: "nestedform" },
        preset: { type: "text", default: "hi" },
      },
    };
    expect(buildDefaults(form, { title: "From record", tags: [{ x: 1 }] })).toEqual({
      title: "From record",
      qty: null,
      active: false,
      tags: [{ x: 1 }],
      address: {},
      preset: "hi",
    });
  });
});

describe("dependencyCandidates", () => {
  it("reads the row sibling first for a relative dependency", () => {
    expect(dependencyCandidates("items.0", "name")).toEqual(["items.0.name", "name"]);
  });

  it("does not prefix an absolute dependency", () => {
    expect(dependencyCandidates("items.0", "items.0.name")).toEqual(["items.0.name"]);
    expect(dependencyCandidates("items.0", "items.0")).toEqual(["items.0"]);
  });

  it("returns the dependency as written outside a row", () => {
    expect(dependencyCandidates("", "name")).toEqual(["name"]);
  });
});

describe("fieldDependencyPaths", () => {
  it("returns nothing when visibility does not depend on values", () => {
    expect(fieldDependencyPaths("title", { type: "text" })).toEqual([]);
    expect(fieldDependencyPaths("title", { type: "text", hidden: true })).toEqual([]);
  });

  it("collects dependsOn (string or array) and trigger.field, stripping []", () => {
    expect(fieldDependencyPaths("title", { type: "text", dependsOn: "serial" })).toEqual(["serial"]);
    expect(fieldDependencyPaths("title", { type: "text", dependsOn: ["a", "b[]"] })).toEqual(["a", "b"]);
    expect(fieldDependencyPaths("title", { type: "text", trigger: { field: "flag", condition: "checked" } })).toEqual([
      "flag",
    ]);
  });

  it("adds the row-sibling path for nested names, keeping the global fallback", () => {
    expect(fieldDependencyPaths("items.0.qty", { type: "number", dependsOn: "name" })).toEqual([
      "items.0.name",
      "name",
    ]);
  });

  it("does not prefix an already absolute dependency twice", () => {
    expect(
      fieldDependencyPaths("items.0.qty", {
        type: "number",
        dependsOn: ["name", "items.0.name"],
        trigger: { field: "name", condition: "notEmpty" },
      }),
    ).toEqual(["items.0.name", "name"]);
  });

  it("keeps a dependency on the parent path itself unprefixed", () => {
    expect(fieldDependencyPaths("items.0.qty", { type: "number", dependsOn: "items.0" })).toEqual(["items.0"]);
  });
});

describe("makeResolver i18n", () => {
  const en = (key: string, params?: TranslationParams) => translate(key, params, undefined, "en");
  const form: FormSchema = {
    fields: {
      rows: { type: "repeater", label: "Rows", minItems: 2, maxItems: 3, form: {} },
    },
  };
  const run = async (values: Record<string, unknown>) => {
    const resolver = makeResolver(form, "create", en);
    return (await (resolver as unknown as (v: unknown) => Promise<{ errors: Record<string, unknown> }>)(values)).errors;
  };

  it("translates repeater min/max messages", async () => {
    const min = JSON.stringify(await run({ rows: [] }));
    expect(min).toContain("Rows: at least 2 item(s).");
    expect(min).not.toMatch(/[А-Яа-яЁё]/);

    const max = JSON.stringify(await run({ rows: [{}, {}, {}, {}] }));
    expect(max).toContain("Rows: at most 3 item(s).");
    expect(max).not.toMatch(/[А-Яа-яЁё]/);
  });

  it("keeps Russian by default", async () => {
    const resolver = makeResolver(form, "create");
    const errors = (
      await (resolver as unknown as (v: unknown) => Promise<{ errors: Record<string, unknown> }>)({ rows: [] })
    ).errors;
    expect(JSON.stringify(errors)).toMatch(/минимум 2/);
  });
});
