import { describe, it, expect } from "vitest";
import { makeResolver } from "./form-schema";
import type { FormSchema } from "@quaestor/spec";

const form: FormSchema = {
  fields: {
    nf: { type: "nestedform", label: "NF", form: { a: { type: "text", rules: "required" } } },
    rep: {
      type: "repeater",
      label: "Rep",
      minItems: 1,
      maxItems: 3,
      form: {
        key: { type: "text", rules: "required" },
        sub: { type: "nestedform", form: { x: { type: "number", rules: "integer" } } },
        inner: { type: "repeater", form: { deep: { type: "text", rules: "required" } } },
      },
    },
  },
};

async function resolve(values: Record<string, unknown>) {
  const r = makeResolver(form);
  const out = await (r as unknown as (v: unknown) => Promise<{ errors: Record<string, unknown> }>)(values);
  return out.errors;
}

describe("nested validation", () => {
  it("validates nestedform fields", async () => {
    const errs = await resolve({ nf: { a: "" }, rep: [] });
    expect(JSON.stringify(errs)).toContain("nf");
  });

  it("validates repeater nested rules per item + min/max", async () => {
    const errs = await resolve({
      nf: { a: "ok" },
      rep: [
        { key: "", sub: { x: "nope" }, inner: [{ deep: "" }] },
        { key: "k", inner: [] },
      ],
    });
    // errors are nested objects/arrays: rep[0].key, rep[0].sub.x, rep[0].inner[0].deep
    const e = errs as { rep?: Array<{ key?: unknown; sub?: { x?: unknown }; inner?: Array<{ deep?: unknown }> }> };
    expect(e.rep?.[0]?.key).toBeTruthy();
    expect(e.rep?.[0]?.sub?.x).toBeTruthy();
    expect(e.rep?.[0]?.inner?.[0]?.deep).toBeTruthy();
  });

  it("enforces repeater min/max items", async () => {
    const minErr = await resolve({ nf: { a: "ok" }, rep: [] });
    expect(JSON.stringify(minErr)).toMatch(/минимум 1/);
    const maxErr = await resolve({
      nf: { a: "ok" },
      rep: Array.from({ length: 4 }, (_, i) => ({ key: "k" + i, inner: [] })),
    });
    expect(JSON.stringify(maxErr)).toMatch(/максимум 3/);
  });
});
