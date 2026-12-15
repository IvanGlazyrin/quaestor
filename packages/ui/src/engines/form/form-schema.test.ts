import { describe, expect, it } from "vitest";
import type { FormSchema } from "@quaestor/spec";
import { buildDefaults, defaultFieldValue } from "./form-schema";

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
