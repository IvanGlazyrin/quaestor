import { describe, it, expect } from "vitest";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import Ajv2020 from "ajv/dist/2020.js";
import { parse as parseYaml } from "yaml";

const schemaPath = resolve(process.cwd(), "../../spec/resource.schema.json");
const examplePath = resolve(process.cwd(), "../../spec/examples/todos.yaml");

const schema = JSON.parse(readFileSync(schemaPath, "utf8"));
const ajv = new Ajv2020({ allErrors: true, strict: false });
const validate = ajv.compile(schema);

describe("resource.schema.json", () => {
  it("accepts the reference TODO resource (YAML -> parsed)", () => {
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

  it("accepts October CMS v1.1.12 aliases", () => {
    const doc = {
      resource: "todos",
      table: "todos",
      label: "Todos",
      modelClass: "Todos\\Models\\Todo",
      requiredPermissions: ["todos.todos.*"],
      customMessages: { flashSave: "Saved", flashDelete: "Deleted", notFound: "Missing" },
      create: { title: "Create", redirect: "todos/todo/update/:id", redirectClose: "todos/todo", flashSave: "Saved" },
      list: {
        recordsPerPage: 20,
        perPageOptions: [10, 20, 50],
        noRecordsMessage: "No records",
        recordUrl: "todos/todo/update/:id",
        showCheckboxes: true,
        showSorting: true,
        showSetup: true,
        showPageNumbers: true,
        defaultSort: { column: "created_at", direction: "desc" },
        columns: [{ name: "created_at", type: "datetime", format: "M j, Y H:i", invisible: false, width: "140px" }],
        filter: "config_filter.yaml",
      },
      form: {
        fields: {
          "name@update": {
            type: "dropdown",
            span: "auto",
            readOnly: false,
            required: true,
            options: { open: "Open", done: "Done" },
          },
          when: { type: "datepicker", mode: "time", format: "H:i" },
          section: { type: "section", label: "Details" },
          body: { type: "partial", path: "$/todos/models/todo/_body.htm" },
          numbers: { type: "repeater", form: { fields: { value: { type: "number" } } }, prompt: "Add" },
        },
      },
    };
    const ok = validate(doc);
    expect(validate.errors ?? []).toEqual([]);
    expect(ok).toBe(true);
  });

  it("accepts currency/options columns and nested group filters", () => {
    const doc = {
      resource: "x",
      table: "x",
      label: "X",
      list: {
        columns: [
          { name: "price", type: "currency", currency: "EUR", width: "120px" },
          { name: "status", type: "selectable", options: { open: "Open", done: "Done" } },
        ],
        filters: {
          range: { type: "daterange" },
          meta: {
            type: "group",
            filters: {
              state: { type: "select", options: ["open", "done"], emptyOption: "Any" },
              qty: { type: "number" },
            },
          },
        },
      },
    };
    const ok = validate(doc);
    expect(validate.errors ?? []).toEqual([]);
    expect(ok).toBe(true);
  });

  it("accepts list import/export flags", () => {
    expect(validate({ resource: "x", table: "x", label: "X", list: { importable: true, exportable: true } })).toBe(
      true,
    );
    expect(validate({ resource: "x", table: "x", label: "X", list: { importable: "yes" } })).toBe(false);
  });

  it("accepts morph relation managers and named pivot fields", () => {
    const doc = {
      resource: "todos",
      table: "todos",
      label: "Todos",
      form: {
        fields: {
          tags: {
            type: "relation",
            relationManager: {
              kind: "morphToMany",
              relatedTable: "tags",
              pivotTable: "taggables",
              pivotForeignKey: "todo_id",
              pivotRelatedKey: "tag_id",
              morphName: "taggable",
              pivotFields: [{ name: "weight", type: "number" }],
            },
          },
        },
      },
    };
    const ok = validate(doc);
    expect(validate.errors ?? []).toEqual([]);
    expect(ok).toBe(true);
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
