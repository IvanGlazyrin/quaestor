import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { parse as parseYaml } from "yaml";
import { normalizeResource } from "@quaestor/spec/normalize-resource";
import type {
  ColumnSchema,
  CustomMessages,
  FieldSchema,
  FilterSchema,
  FormDesign,
  FormPageConfig,
  FormSchema,
  ListSchema,
  ResourcePermissions,
  ResourceSchema,
} from "@quaestor/spec";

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

/** Zero-valued Go ints are indistinguishable from absent; project both as null. */
function zeroToNull(value: number | undefined): Json {
  return value === undefined || value === 0 ? null : value;
}

/** Optional Go `*bool`: absent stays null instead of collapsing into false. */
function boolOrNull(value: boolean | undefined): Json {
  return value === undefined ? null : value;
}

/** Empty maps normalize to null so `{}` defaults match an absent Go/PHP value. */
function objectOrNull(value: unknown): Json {
  if (value === null || value === undefined) return null;
  if (typeof value === "object" && !Array.isArray(value) && Object.keys(value as object).length === 0) return null;
  return value as Json;
}

/** Empty slices normalize to null so nil Go slices match absent PHP values. */
function arrayOrNull(value: unknown): Json {
  if (value === null || value === undefined) return null;
  if (Array.isArray(value) && value.length === 0) return null;
  return value as Json;
}

/**
 * FieldSchema keys that exist in the contract but cannot be emitted by the Go
 * reference adapter: adapters/laravel-go/schema.go has no struct field for them.
 * The shared fixture therefore cannot compare them across TS/Go/PHP. The list
 * is explicit (and checked against the contract below) instead of silently
 * forgetting the keys.
 */
const CONTRACT_ONLY_FIELD_KEYS = [
  "comment", // Go only represents commentAbove
  "relationSearchUrl",
  "sortableItems",
  "conditions",
  "valueFrom",
  "select",
  "clickable",
  "nested",
  "useTabs",
  "style",
  "placement",
  "groups",
  "deferredBinding",
  "pivot",
] as const;

/** FormPageConfig keys without a Go FormPage struct field (contract-only). */
const CONTRACT_ONLY_FORM_PAGE_KEYS = [
  "flashSave", // page-level flash fields live only in customMessages
  "flashDelete",
  "notFound",
  "close",
  "refresh",
  "context",
] as const;

function projectOptions(options: unknown): Json {
  return arrayOrNull(options);
}

function projectNestedForm(form: FieldSchema["form"]): Json {
  if (!form) return null;
  if (Array.isArray(form)) return form.map((field) => projectField(field));
  return projectFields(form);
}

/**
 * Canonical field projection shared with the Go and PHP fixture tests: every
 * FieldSchema key the Go reference adapter can represent. A key added to the
 * projection is compared strictly, so an extra, missing or differently
 * normalized value fails. Contract-only keys are listed in
 * CONTRACT_ONLY_FIELD_KEYS and must stay out of the projection.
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
    options: projectOptions(field.options),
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
    minItems: zeroToNull(field.minItems),
    maxItems: zeroToNull(field.maxItems),
    min: field.min ?? null,
    max: field.max ?? null,
    step: field.step ?? null,
    accept: nullIfEmpty(field.accept),
    maxSize: zeroToNull(field.maxSize),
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

function projectFields(fields: Record<string, FieldSchema> | undefined): Json {
  const entries = Object.entries(fields ?? {});
  if (!entries.length) return null;
  return Object.fromEntries(entries.map(([name, field]) => [name, projectField(field)])) as Json;
}

function projectTabMap(tabs: Record<string, Record<string, FieldSchema>> | undefined): Json {
  const entries = Object.entries(tabs ?? {});
  if (!entries.length) return null;
  return Object.fromEntries(entries.map(([tab, fields]) => [tab, projectFields(fields)])) as Json;
}

/** Canonical form projection: fields + both tab maps. */
function projectForm(form: FormSchema | undefined): Json {
  if (!form) return null;
  return {
    fields: projectFields(form.fields),
    tabs: projectTabMap(form.tabs),
    secondaryTabs: projectTabMap(form.secondaryTabs),
  };
}

/** Canonical filter projection shared with the Go and PHP fixture tests. */
function projectFilter(filter: FilterSchema): Record<string, Json> {
  return {
    name: nullIfEmpty(filter.name),
    label: nullIfEmpty(filter.label),
    type: nullIfEmpty(filter.type),
    model: nullIfEmpty(filter.model),
    modelClass: nullIfEmpty(filter.modelClass),
    labelField: nullIfEmpty(filter.labelField),
    valueField: nullIfEmpty(filter.valueField),
    nameFrom: nullIfEmpty(filter.nameFrom),
    options: projectOptions(filter.options),
    emptyOption: nullIfEmpty(filter.emptyOption),
    scope: nullIfEmpty(filter.scope),
    default: jsonOrNull(filter.default),
    conditions: jsonOrNull(filter.conditions),
    orderBy: nullIfEmpty(filter.orderBy),
    order: nullIfEmpty(filter.order),
    filters: projectFilters(filter.filters),
  };
}

function projectFilters(filters: FilterSchema[] | undefined): Json {
  if (!filters?.length) return null;
  return filters.map(projectFilter);
}

function projectSort(sort: ListSchema["defaultSort"]): Json {
  if (!sort) return null;
  return {
    field: nullIfEmpty(sort.field),
    dir: nullIfEmpty(sort.dir),
    column: nullIfEmpty(sort.column),
    direction: nullIfEmpty(sort.direction),
  };
}

/** Canonical column projection: the full Go Column struct surface. */
function projectColumn(column: ColumnSchema): Json {
  return {
    name: nullIfEmpty(column.name),
    label: nullIfEmpty(column.label),
    type: nullIfEmpty(column.type),
    sortable: column.sortable === true,
    searchable: column.searchable === true,
    renderer: nullIfEmpty(column.renderer),
    relation: nullIfEmpty(column.relation),
    invisible: column.invisible === true,
    cssClass: nullIfEmpty(column.cssClass),
    width: nullIfEmpty(column.width),
    format: nullIfEmpty(column.format),
    valueFrom: nullIfEmpty(column.valueFrom),
    select: nullIfEmpty(column.select),
    clickable: column.clickable === true,
    conditions: jsonOrNull(column.conditions),
    scope: nullIfEmpty(column.scope),
    orderBy: nullIfEmpty(column.orderBy),
    order: nullIfEmpty(column.order),
    nameFrom: nullIfEmpty(column.nameFrom),
    path: nullIfEmpty(column.path),
    currency: nullIfEmpty(column.currency),
    options: projectOptions(column.options),
  };
}

function projectColumns(columns: ColumnSchema[] | undefined): Json {
  if (!columns?.length) return null;
  return columns.map(projectColumn);
}

/** Canonical list projection: the full Go ListSchema surface. */
function projectList(list: ListSchema | undefined): Json {
  if (!list) return null;
  return {
    defaultSort: projectSort(list.defaultSort),
    perPage: zeroToNull(list.perPage),
    recordsPerPage: zeroToNull(list.recordsPerPage),
    perPageOptions: arrayOrNull(list.perPageOptions),
    searchable: arrayOrNull(list.searchable),
    columns: projectColumns(list.columns),
    filters: projectFilters(list.filters),
    bulkActions: arrayOrNull(list.bulkActions),
    noRecordsMessage: nullIfEmpty(list.noRecordsMessage),
    recordUrl: nullIfEmpty(list.recordUrl),
    recordOnClick: nullIfEmpty(list.recordOnClick),
    showCheckboxes: boolOrNull(list.showCheckboxes),
    showSorting: boolOrNull(list.showSorting),
    showSetup: boolOrNull(list.showSetup),
    showPageNumbers: boolOrNull(list.showPageNumbers),
    importable: list.importable === true,
    exportable: list.exportable === true,
    toolbar: jsonOrNull(list.toolbar),
    filter: jsonOrNull(list.filter),
    modelClass: nullIfEmpty(list.modelClass),
    name: nullIfEmpty(list.name),
    title: nullIfEmpty(list.title),
    context: nullIfEmpty(list.context),
  };
}

/** Canonical customMessages projection (top-level and per FormPage). */
function projectMessages(messages: CustomMessages | undefined): Json {
  return {
    notFound: nullIfEmpty(messages?.notFound),
    flashSave: nullIfEmpty(messages?.flashSave),
    flashCreate: nullIfEmpty(messages?.flashCreate),
    flashUpdate: nullIfEmpty(messages?.flashUpdate),
    flashDelete: nullIfEmpty(messages?.flashDelete),
  };
}

/** Canonical design projection: the full Go FormDesign surface. */
function projectDesign(design: FormDesign | undefined): Json {
  return {
    displayMode: nullIfEmpty(design?.displayMode),
    horizontalMode: design?.horizontalMode === true,
    surveyMode: design?.surveyMode === true,
    size: jsonOrNull(design?.size),
    sidebarSize: zeroToNull(design?.sidebarSize),
    secondaryLabel: nullIfEmpty(design?.secondaryLabel),
    changeMonitor: design?.changeMonitor === true,
  };
}

/** Canonical FormPage projection: every key the Go FormPage can emit. */
function projectFormPage(page: FormPageConfig | undefined): Json {
  if (!page) return null;
  return {
    title: nullIfEmpty(page.title),
    redirect: nullIfEmpty(page.redirect),
    redirectClose: nullIfEmpty(page.redirectClose),
    form: projectForm(page.form),
    customMessages: projectMessages(page.customMessages),
    design: projectDesign(page.design),
  };
}

function projectPermissions(permissions: ResourcePermissions | undefined): Json {
  return {
    view: nullIfEmpty(permissions?.view),
    manage: nullIfEmpty(permissions?.manage),
    modelView: nullIfEmpty(permissions?.modelView),
    modelCreate: nullIfEmpty(permissions?.modelCreate),
    modelUpdate: nullIfEmpty(permissions?.modelUpdate),
    modelDelete: nullIfEmpty(permissions?.modelDelete),
  };
}

function projectNavigation(navigation: ResourceSchema["navigation"]): Json {
  return {
    group: nullIfEmpty(navigation?.group),
    order: zeroToNull(navigation?.order),
    hidden: navigation?.hidden === true,
    url: nullIfEmpty(navigation?.url),
  };
}

/**
 * Canonical resource projection: the whole normalized document restricted to
 * the keys the Go reference adapter can emit. `october-normalization.expected.json`
 * is this projection, so every key here is compared strictly in all three tests.
 */
function projectResource(resource: ResourceSchema): Json {
  return {
    resource: nullIfEmpty(resource.resource),
    table: nullIfEmpty(resource.table),
    label: nullIfEmpty(resource.label),
    icon: nullIfEmpty(resource.icon),
    name: nullIfEmpty(resource.name),
    modelClass: nullIfEmpty(resource.modelClass),
    defaultRedirect: nullIfEmpty(resource.defaultRedirect),
    requiredPermissions: arrayOrNull(resource.requiredPermissions),
    permissions: projectPermissions(resource.permissions),
    navigation: projectNavigation(resource.navigation),
    design: projectDesign(resource.design),
    create: projectFormPage(resource.create),
    update: projectFormPage(resource.update),
    preview: projectFormPage(resource.preview),
    customMessages: projectMessages(resource.customMessages),
    list: projectList(resource.list),
    form: projectForm(resource.form),
  };
}

/** Explicit members of an interface in the shared contract (index signatures skipped). */
function contractMembers(interfaceName: string): string[] {
  const source = readFileSync(resolve(fixtureDir, "..", "inertia-contract.ts"), "utf8");
  const start = source.indexOf(`export interface ${interfaceName} {`);
  if (start < 0) throw new Error(`contract interface ${interfaceName} not found`);
  const end = source.indexOf("\n}", start);
  if (end < 0) throw new Error(`contract interface ${interfaceName} is not closed`);
  const body = source.slice(start, end);
  return [...body.matchAll(/^ {2}([A-Za-z_$][\w$]*)\??:/gm)].map((match) => match[1] as string);
}

/**
 * The projection plus its explicit exclusions must cover the contract
 * interface: no contract key is silently dropped and none is both compared and
 * excluded. Every projected key must be an explicit contract member (the index
 * signature is not an escape hatch for the canonical projection).
 */
function expectProjectionPartition(
  interfaceName: string,
  projected: Record<string, Json>,
  excluded: readonly string[] = [],
): void {
  const members = contractMembers(interfaceName);
  const projectedKeys = Object.keys(projected);
  const handled = new Set<string>([...projectedKeys, ...excluded]);
  for (const key of projectedKeys) expect(members).toContain(key);
  for (const key of excluded) {
    expect(members).toContain(key);
    expect(projectedKeys).not.toContain(key);
  }
  for (const member of members) expect(handled).toContain(member);
  expect(new Set(members).size).toBe(members.length);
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

    // The whole normalized document is projected: an extra, missing or
    // differently normalized key anywhere fails the comparison below.
    expect(projectResource(result)).toEqual(expected);
  });

  it("keeps the projections and contract-only exclusions partitioning the contract", () => {
    expectProjectionPartition("FieldSchema", projectField({} as FieldSchema), CONTRACT_ONLY_FIELD_KEYS);
    expectProjectionPartition(
      "FormPageConfig",
      projectFormPage({} as FormPageConfig) as Record<string, Json>,
      CONTRACT_ONLY_FORM_PAGE_KEYS,
    );
    // reorder/reorderColumn are Quaestor-native list keys, not October aliases:
    // the shared fixture does not carry them and the reorder behavior is
    // covered by ListEngine.reorder.test.tsx and the Go adapter reorder tests.
    expectProjectionPartition("ListSchema", projectList({} as ListSchema) as Record<string, Json>, [
      "reorder",
      "reorderColumn",
    ]);
    expectProjectionPartition("ColumnSchema", projectColumn({} as ColumnSchema) as Record<string, Json>);
    expectProjectionPartition("FilterSchema", projectFilter({} as FilterSchema));
    expectProjectionPartition("FormSchema", projectForm({} as FormSchema) as Record<string, Json>);
    expectProjectionPartition("FormDesign", projectDesign(undefined) as Record<string, Json>);
    expectProjectionPartition("ResourcePermissions", projectPermissions(undefined) as Record<string, Json>);
    expectProjectionPartition("CustomMessages", projectMessages(undefined) as Record<string, Json>);
    expectProjectionPartition("ResourceSchema", projectResource({} as ResourceSchema) as Record<string, Json>);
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
