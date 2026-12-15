import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { parse as parseYaml } from "yaml";
import { normalizeResource } from "@quaestor/spec/normalize-resource";

const fixtureDir = resolve(process.cwd(), "../../spec/fixtures");

describe("October CMS schema normalization", () => {
  it("maps October v1.1.12 aliases onto Quaestor canonical schema", () => {
    const result = normalizeResource({
      resource: "todos",
      table: "todos",
      label: "Todos",
      modelClass: "Todos\\Models\\Todo",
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
      customMessages: { flashSave: "Saved", flashDelete: "Deleted", notFound: "Missing" },
      create: { title: "Create", redirect: "todos/todo/update/:id", redirectClose: "todos/todo" },
    });

    expect(result.modelClass).toBe("Todos\\Models\\Todo");
    expect(result.list?.perPage).toBe(20);
    expect(result.list?.recordsPerPage).toBe(20);
    expect(result.list?.perPageOptions).toEqual([10, 20, 50]);
    expect(result.list?.noRecordsMessage).toBe("No records");
    expect(result.list?.recordUrl).toBe("todos/todo/update/:id");
    expect(result.list?.showCheckboxes).toBe(true);
    expect(result.list?.defaultSort).toEqual({ field: "created_at", dir: "desc", column: "created_at", direction: "desc" });

    const fields = result.form?.fields ?? {};
    // `span: auto` is a valid contract span and is kept lossless (UI maps auto/adaptive).
    expect(fields.name).toMatchObject({ type: "select", span: "auto", readOnly: false, readonly: false, required: true });
    expect(fields.name?.rules).toContain("required");
    expect(fields.name?.options).toEqual([
      { value: "open", label: "Open" },
      { value: "done", label: "Done" },
    ]);
    expect(fields["name@update"]).toBeUndefined();
    expect(fields.when).toMatchObject({ type: "time", mode: "time", format: "H:i" });
    expect(fields.section?.type).toBe("section");
    expect(fields.body).toMatchObject({ type: "partial", path: "$/todos/models/todo/_body.htm" });
    expect(fields.numbers?.form).toMatchObject({ value: { type: "number" } });
    expect(fields.numbers?.prompt).toBe("Add");

    expect(result.customMessages).toMatchObject({ flashSave: "Saved", flashDelete: "Deleted", notFound: "Missing" });
    expect(result.create?.title).toBe("Create");
  });

  it("matches the shared cross-adapter fixture", () => {
    const input = parseYaml(readFileSync(resolve(fixtureDir, "october-normalization.yaml"), "utf8"));
    const expected = JSON.parse(readFileSync(resolve(fixtureDir, "october-normalization.expected.json"), "utf8"));
    const result = normalizeResource(input);
    const fields = result.form?.fields ?? {};

    for (const [name, want] of Object.entries(expected.form.fields as Record<string, Record<string, unknown>>)) {
      const got = fields[name] as Record<string, unknown> | undefined;
      expect(got, `field ${name}`).toBeDefined();
      for (const [key, value] of Object.entries(want)) {
        expect(got?.[key], `${name}.${key}`).toEqual(value);
      }
    }
    for (const suffixed of ["slug@update", "published@create", "meta@tab", "hero@vendor"]) {
      expect(fields[suffixed]).toBeUndefined();
    }
  });

  it("resolves contradictory sort aliases canonically", () => {
    const result = normalizeResource({
      resource: "todos",
      table: "todos",
      label: "Todos",
      list: { defaultSort: { field: "created_at", dir: "asc", column: "updated_at", direction: "desc" } },
    });
    expect(result.list?.defaultSort).toMatchObject({
      field: "created_at", dir: "asc", column: "created_at", direction: "asc",
    });
  });
});
