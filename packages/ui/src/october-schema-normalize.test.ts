import { describe, expect, it } from "vitest";
import { normalizeResource } from "@quaestor/spec/normalize-resource";

describe("October CMS schema normalization", () => {
  it("maps October v1.1.12 aliases onto Quaestor canonical schema", () => {
    const result = normalizeResource({
      resource: "activators",
      table: "todos",
      label: "Activators",
      modelClass: "Todos\\Models\\Todo",
      list: {
        recordsPerPage: 20,
        perPageOptions: [10, 20, 50],
        noRecordsMessage: "No records",
        recordUrl: "todos/feedactivator/update/:id",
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
            options: { feed: "Feed", relax: "Relax" },
          },
          when: { type: "datepicker", mode: "time", format: "H:i" },
          section: { type: "section", label: "Details" },
          body: { type: "partial", path: "$/todos/models/activator/_body.htm" },
          numbers: { type: "repeater", form: { fields: { value: { type: "number" } } }, prompt: "Add" },
        },
      },
      customMessages: { flashSave: "Saved", flashDelete: "Deleted", notFound: "Missing" },
      create: { title: "Create", redirect: "todos/feedactivator/update/:id", redirectClose: "todos/feedactivator" },
    });

    expect(result.modelClass).toBe("Todos\\Models\\Todo");
    expect(result.list?.perPage).toBe(20);
    expect(result.list?.recordsPerPage).toBe(20);
    expect(result.list?.perPageOptions).toEqual([10, 20, 50]);
    expect(result.list?.noRecordsMessage).toBe("No records");
    expect(result.list?.recordUrl).toBe("todos/feedactivator/update/:id");
    expect(result.list?.showCheckboxes).toBe(true);
    expect(result.list?.defaultSort).toEqual({ field: "created_at", dir: "desc", column: "created_at", direction: "desc" });

    const fields = result.form?.fields ?? {};
    expect(fields.name).toMatchObject({ type: "select", span: "adaptive", readOnly: false, readonly: false, required: true });
    expect(fields.name?.rules).toContain("required");
    expect(fields.name?.options).toEqual([
      { value: "feed", label: "Feed" },
      { value: "relax", label: "Relax" },
    ]);
    expect(fields["name@update"]).toBeUndefined();
    expect(fields.when).toMatchObject({ type: "time", mode: "time", format: "H:i" });
    expect(fields.section?.type).toBe("section");
    expect(fields.body).toMatchObject({ type: "partial", path: "$/todos/models/activator/_body.htm" });
    expect(fields.numbers?.form).toMatchObject({ value: { type: "number" } });
    expect(fields.numbers?.prompt).toBe("Add");

    expect(result.customMessages).toMatchObject({ flashSave: "Saved", flashDelete: "Deleted", notFound: "Missing" });
    expect(result.create?.title).toBe("Create");
  });
});
