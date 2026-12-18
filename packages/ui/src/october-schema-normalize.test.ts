import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { parse as parseYaml } from "yaml";
import { normalizeResource } from "@quaestor/spec/normalize-resource";
import type { FieldSchema, FilterSchema } from "@quaestor/spec";

const fixtureDir = resolve(process.cwd(), "../../spec/fixtures");

type Json = null | boolean | number | string | Json[] | { [key: string]: Json };

function nullIfEmpty(value: unknown): Json {
  if (value === null || value === undefined || value === "") return null;
  return value as Json;
}

function jsonOrNull(value: unknown): Json {
  if (value === null || value === undefined) return null;
  return value as Json;
}

/** Empty maps normalize to null so `{}` defaults match an absent Go/PHP value. */
function objectOrNull(value: unknown): Json {
  if (value === null || value === undefined) return null;
  if (typeof value === "object" && !Array.isArray(value) && Object.keys(value as object).length === 0) return null;
  return value as Json;
}

function projectNestedForm(form: FieldSchema["form"]): Json {
  if (!form) return null;
  if (Array.isArray(form)) return form.map((field) => projectField(field));
  return Object.fromEntries(Object.entries(form).map(([name, field]) => [name, projectField(field)])) as Json;
}

/**
 * Canonical field projection shared with the Go and PHP fixture tests.
 * Covers the full FieldSchema surface the Go reference adapter can emit (60
 * keys, including the recursive `form`): a key added to the projection is
 * compared strictly, so an extra, missing or differently normalized value
 * fails. Contract-only keys (sortableItems, relationSearchUrl, conditions,
 * valueFrom, select, clickable, nested, useTabs, style, placement, groups,
 * deferredBinding, pivot) are excluded because Go never emits them; the
 * top-level sections outside form.fields/list.filters/customMessages are
 * covered by the adapters' own tests.
 */
function projectField(field: FieldSchema): Record<string, Json> {
  return {
    type: field.type,
    span: field.span ?? null,
    readOnly: field.readOnly === true,
    readonly: field.readonly === true,
    required: field.required === true,
    disabled: field.disabled === true,
    rules: nullIfEmpty(field.rules),
    options: (field.options as Json | undefined) ?? null,
    mode: nullIfEmpty(field.mode),
    format: nullIfEmpty(field.format),
    placeholder: nullIfEmpty(field.placeholder),
    hint: nullIfEmpty(field.hint),
    path: nullIfEmpty(field.path),
    labelField: nullIfEmpty(field.labelField),
    nameFrom: nullIfEmpty(field.nameFrom),
    tab: nullIfEmpty(field.tab),
    tabSuffix: field.tabSuffix === true,
    vendor: field.vendor === true,
    customSuffix: nullIfEmpty(field.customSuffix),
    hiddenOnCreate: field.hiddenOnCreate === true,
    hiddenOnUpdate: field.hiddenOnUpdate === true,
    createOnly: field.createOnly === true,
    updateOnly: field.updateOnly === true,
    label: nullIfEmpty(field.label),
    default: jsonOrNull(field.default),
    hidden: field.hidden === true,
    cssClass: nullIfEmpty(field.cssClass),
    comment: nullIfEmpty(field.comment),
    commentAbove: nullIfEmpty(field.commentAbove),
    collapsible: field.collapsible === true,
    collapsed: field.collapsed === true,
    dependsOn: jsonOrNull(field.dependsOn),
    trigger: jsonOrNull(field.trigger),
    optionsSource: nullIfEmpty(field.optionsSource),
    relation: nullIfEmpty(field.relation),
    model: nullIfEmpty(field.model),
    valueField: nullIfEmpty(field.valueField),
    multiple: field.multiple === true,
    form: projectNestedForm(field.form),
    minItems: field.minItems ?? null,
    maxItems: field.maxItems ?? null,
    min: field.min ?? null,
    max: field.max ?? null,
    step: field.step ?? null,
    accept: nullIfEmpty(field.accept),
    maxSize: field.maxSize ?? null,
    disk: nullIfEmpty(field.disk),
    uploadUrl: nullIfEmpty(field.uploadUrl),
    widget: nullIfEmpty(field.widget),
    props: objectOrNull(field.props),
    prompt: nullIfEmpty(field.prompt),
    emptyOption: nullIfEmpty(field.emptyOption),
    orderBy: nullIfEmpty(field.orderBy),
    scope: nullIfEmpty(field.scope),
    size: jsonOrNull(field.size),
    language: nullIfEmpty(field.language),
    html: nullIfEmpty(field.html),
    attributes: objectOrNull(field.attributes),
    modelClass: nullIfEmpty(field.modelClass),
    relationManager: jsonOrNull(field.relationManager),
  };
}

/** Canonical filter projection shared with the Go and PHP fixture tests. */
function projectFilter(filter: FilterSchema): Record<string, Json> {
  const nested = filter.filters ?? [];
  return {
    name: nullIfEmpty(filter.name),
    type: nullIfEmpty(filter.type),
    label: nullIfEmpty(filter.label),
    default: (filter.default as Json | undefined) ?? null,
    options: (filter.options as Json | undefined) ?? null,
    scope: nullIfEmpty(filter.scope),
    labelField: nullIfEmpty(filter.labelField),
    nameFrom: nullIfEmpty(filter.nameFrom),
    filters: nested.length ? nested.map(projectFilter) : null,
  };
}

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
    expect(result.list?.defaultSort).toEqual({
      field: "created_at",
      dir: "desc",
      column: "created_at",
      direction: "desc",
    });

    const fields = result.form?.fields ?? {};
    // `span: auto` is a valid contract span and is kept lossless (UI maps auto/adaptive).
    expect(fields.name).toMatchObject({
      type: "select",
      span: "auto",
      readOnly: false,
      readonly: false,
      required: true,
    });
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

  it("matches the shared cross-adapter fixture in full", () => {
    const input = parseYaml(readFileSync(resolve(fixtureDir, "october-normalization.yaml"), "utf8"));
    const expected = JSON.parse(readFileSync(resolve(fixtureDir, "october-normalization.expected.json"), "utf8"));
    const result = normalizeResource(input);

    // Every field the normalizer emits is projected - an extra or missing
    // field fails the whole-document comparison below.
    const fields = Object.fromEntries(
      Object.entries(result.form?.fields ?? {}).map(([name, field]) => [name, projectField(field)]),
    );
    const filters = (result.list?.filters ?? []).map(projectFilter);
    const messages = result.customMessages ?? {};

    const actual = {
      form: { fields },
      list: { filters },
      customMessages: {
        notFound: messages.notFound ?? "",
        flashSave: messages.flashSave ?? "",
        flashCreate: messages.flashCreate ?? "",
        flashUpdate: messages.flashUpdate ?? "",
        flashDelete: messages.flashDelete ?? "",
      },
    };

    expect(actual).toEqual(expected);
  });

  it("resolves contradictory sort aliases canonically", () => {
    const result = normalizeResource({
      resource: "todos",
      table: "todos",
      label: "Todos",
      list: { defaultSort: { field: "created_at", dir: "asc", column: "updated_at", direction: "desc" } },
    });
    expect(result.list?.defaultSort).toMatchObject({
      field: "created_at",
      dir: "asc",
      column: "created_at",
      direction: "asc",
    });
  });

  it("treats list.scopes as an alias for list.filters", () => {
    const fromScopes = normalizeResource({
      resource: "todos",
      table: "todos",
      label: "Todos",
      list: { scopes: { status: { type: "switch", label: "Status" } } },
    });
    expect(fromScopes.list?.filters).toMatchObject([{ name: "status", type: "switch", label: "Status" }]);

    // Explicit filters win when both aliases are present.
    const both = normalizeResource({
      resource: "todos",
      table: "todos",
      label: "Todos",
      list: { filters: { grouped: { label: "Grouped" } }, scopes: { ignored: { type: "text" } } },
    });
    expect(both.list?.filters).toMatchObject([{ name: "grouped", type: "group" }]);
  });
});
