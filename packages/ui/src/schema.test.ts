import { describe, it, expect } from "vitest";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import Ajv2020 from "ajv/dist/2020.js";
import { parse as parseYaml } from "yaml";

const schemaPath = resolve(process.cwd(), "../../spec/resource.schema.json");
const examplePath = resolve(process.cwd(), "../../spec/examples/sensors.yaml");

const schema = JSON.parse(readFileSync(schemaPath, "utf8"));
const ajv = new Ajv2020({ allErrors: true, strict: false });
const validate = ajv.compile(schema);

describe("resource.schema.json", () => {
  it("accepts the reference sensors resource (YAML -> parsed)", () => {
    const doc = parseYaml(readFileSync(examplePath, "utf8"));
    const ok = validate(doc);
    expect(validate.errors ?? []).toEqual([]);
    expect(ok).toBe(true);
  });

  it("requires resource, table, label", () => {
    expect(validate({ table: "x", label: "X" })).toBe(false);
    expect(validate({ resource: "x", label: "X" })).toBe(false);
    expect(validate({ resource: "x", table: "x" })).toBe(false);
  });

  it("rejects unknown top-level keys", () => {
    expect(validate({ resource: "x", table: "x", label: "X", bogus: 1 })).toBe(false);
  });

  it("rejects invalid widget type format + bad span", () => {
    const doc = {
      resource: "x",
      table: "x",
      label: "X",
      form: { fields: { a: { type: "", span: "middle" } } },
    };
    expect(validate(doc)).toBe(false);
  });

  it("rejects unknown list column keys + invalid sort dir", () => {
    const doc = {
      resource: "x",
      table: "x",
      label: "X",
      list: { defaultSort: { field: "id", dir: "sideways" }, columns: [{ name: "id", nope: 1 }] },
    };
    expect(validate(doc)).toBe(false);
  });

  it("accepts repeater nested form + trigger/dependsOn", () => {
    const doc = {
      resource: "x",
      table: "x",
      label: "X",
      form: {
        fields: {
          kind: { type: "select", options: [{ value: "a", label: "A" }] },
          extra: { type: "text", dependsOn: "kind", trigger: { action: "show", field: "kind", condition: "value[a]" } },
          rows: { type: "repeater", form: { key: { type: "text" }, value: { type: "number" } } },
        },
      },
    };
    const ok = validate(doc);
    expect(validate.errors ?? []).toEqual([]);
    expect(ok).toBe(true);
  });
});
