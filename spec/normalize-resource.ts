import type {
  ColumnSchema,
  FieldSchema,
  FilterSchema,
  FormPageConfig,
  FormSchema,
  ListSchema,
  ResourceSchema,
  SelectOption,
} from "./inertia-contract";

/** October CMS v1.1.12 aliases -> Quaestor canonical schema. */
export function normalizeResource(input: unknown): ResourceSchema {
  const raw = asRecord(input);
  const resource = { ...raw } as unknown as ResourceSchema;

  resource.name = stringValue(raw.name);
  resource.modelClass = stringValue(raw.modelClass);
  resource.requiredPermissions = arrayOfStrings(raw.requiredPermissions);
  resource.customMessages = normalizeCustomMessages(raw.customMessages);
  resource.form = normalizeForm(raw.form);
  resource.list = normalizeList(raw.list);
  resource.create = normalizeFormPage(raw.create);
  resource.update = normalizeFormPage(raw.update);
  resource.preview = normalizeFormPage(raw.preview);
  resource.defaultRedirect = stringValue(raw.defaultRedirect);
  resource.design = asRecord(raw.design) as ResourceSchema["design"];

  return resource;
}

export function normalizeForm(input: unknown): FormSchema | undefined {
  if (input == null) return undefined;
  const raw = asRecord(input);
  return {
    ...raw,
    fields: normalizeFields(raw.fields ?? {}),
    tabs: normalizeTabMap(raw.tabs),
    secondaryTabs: normalizeTabMap(raw.secondaryTabs),
  };
}

export function normalizeFields(input: unknown): Record<string, FieldSchema> {
  const raw = asRecord(input);
  const out: Record<string, FieldSchema> = {};
  for (const [key, value] of Object.entries(raw)) {
    const [name, field] = normalizeField(key, value);
    if (name === null) continue;
    out[name] = field;
  }
  return out;
}

export function normalizeField(inputName: string, input: unknown): [string | null, FieldSchema] {
  const raw = asRecord(input);
  const { name, suffix } = splitFieldSuffix(inputName);
  const type = normalizeWidgetType(stringValue(raw.type) || "text", raw);
  const span = normalizeSpan(raw.span);
  const readonly = raw.readOnly ?? raw.readonly ?? false;
  const rules = rulesString(raw.rules);
  const required = raw.required === true || hasRule(rules, "required");

  const field: FieldSchema = {
    ...raw,
    label: stringValue(raw.label),
    type,
    span,
    rules: addRequiredRule(rules, raw.required === true),
    default: raw.default,
    readOnly: readonly === true,
    readonly: readonly === true,
    required,
    disabled: raw.disabled === true,
    hidden: raw.hidden === true || stringValue(raw.cssClass).split(/\s+/).includes("hidden"),
    hiddenOnCreate: raw.hiddenOnCreate === true || suffix === "@update" || raw.updateOnly === true,
    hiddenOnUpdate: raw.hiddenOnUpdate === true || suffix === "@create" || raw.createOnly === true,
    createOnly: raw.createOnly === true || suffix === "@create",
    updateOnly: raw.updateOnly === true || suffix === "@update",
    tabSuffix: raw.tabSuffix === true || suffix === "@tab",
    tab: stringValue(raw.tab) || (suffix === "@tab" ? name : ""),
    vendor: raw.vendor === true || suffix === "@vendor",
    customSuffix:
      stringValue(raw.customSuffix) ||
      (suffix && !["@update", "@create", "@tab", "@vendor"].includes(suffix) ? suffix.slice(1) : ""),
    placeholder: stringValue(raw.placeholder),
    hint: stringValue(raw.hint),
    comment: stringValue(raw.comment),
    commentAbove: stringValue(raw.commentAbove),
    cssClass: stringValue(raw.cssClass),
    attributes: asRecord(raw.attributes) as Record<string, unknown>,
    dependsOn: raw.dependsOn as FieldSchema["dependsOn"],
    trigger: raw.trigger as FieldSchema["trigger"],
    options: normalizeOptions(raw.options),
    optionsSource: stringValue(raw.optionsSource),
    relation: stringValue(raw.relation),
    model: stringValue(raw.model ?? raw.modelClass),
    labelField: stringValue(raw.labelField ?? raw.nameFrom),
    nameFrom: stringValue(raw.nameFrom ?? raw.labelField),
    valueField: stringValue(raw.valueField),
    multiple: raw.multiple === true,
    relationSearchUrl: stringValue(raw.relationSearchUrl),
    form: normalizeNestedForm(raw.form),
    minItems: numberValue(raw.minItems),
    maxItems: numberValue(raw.maxItems),
    sortableItems: raw.sortableItems !== false,
    min: numberValue(raw.min),
    max: numberValue(raw.max),
    step: numberValue(raw.step),
    mode: stringValue(raw.mode),
    accept: stringValue(raw.accept),
    maxSize: numberValue(raw.maxSize),
    disk: stringValue(raw.disk),
    uploadUrl: stringValue(raw.uploadUrl),
    widget: stringValue(raw.widget),
    props: asRecord(raw.props) as Record<string, unknown>,
    relationManager: raw.relationManager as FieldSchema["relationManager"],
  };

  // Preserve unknown October keys for adapters/custom widgets; no silent loss.
  return [name, field];
}

function normalizeNestedForm(input: unknown): FieldSchema["form"] {
  if (input == null) return undefined;
  if (Array.isArray(input)) return input.map((f) => normalizeField("", f)[1]);
  const raw = asRecord(input);
  if (raw.fields != null) return normalizeFields(raw.fields);
  return normalizeFields(raw);
}

function normalizeTabMap(input: unknown): Record<string, Record<string, FieldSchema>> | undefined {
  if (input == null) return undefined;
  const raw = asRecord(input);
  const out: Record<string, Record<string, FieldSchema>> = {};
  for (const [tab, fields] of Object.entries(raw)) out[tab] = normalizeFields(fields);
  return out;
}

export function normalizeList(input: unknown): ListSchema | undefined {
  if (input == null) return undefined;
  const raw = asRecord(input);
  const defaultSort = normalizeSort(raw.defaultSort);
  const perPage = numberValue(raw.perPage ?? raw.recordsPerPage);
  return {
    ...raw,
    defaultSort,
    perPage,
    recordsPerPage: numberValue(raw.recordsPerPage ?? raw.perPage),
    perPageOptions: arrayOfNumbers(raw.perPageOptions),
    searchable: arrayOfStrings(raw.searchable),
    columns: normalizeColumns(raw.columns),
    filters: normalizeFilters(raw.filters ?? raw.scopes),
    bulkActions: arrayOfStrings(raw.bulkActions),
    noRecordsMessage: stringValue(raw.noRecordsMessage),
    recordUrl: stringValue(raw.recordUrl),
    recordOnClick: stringValue(raw.recordOnClick),
    showCheckboxes: optionalBool(raw.showCheckboxes),
    showSorting: optionalBool(raw.showSorting),
    showSetup: optionalBool(raw.showSetup),
    showPageNumbers: optionalBool(raw.showPageNumbers),
    toolbar: raw.toolbar,
    filter: raw.filter,
    modelClass: stringValue(raw.modelClass),
    title: stringValue(raw.title),
    name: stringValue(raw.name),
    context: stringValue(raw.context),
  };
}

function normalizeSort(input: unknown): ListSchema["defaultSort"] {
  if (input == null) return undefined;
  if (typeof input === "string") {
    const [rawField, rawDir] = input.trim().split(/\s+/);
    const field = rawField || "id";
    const dir = rawDir === "desc" ? "desc" : "asc";
    return { field, dir, column: field, direction: dir };
  }
  const raw = asRecord(input);
  const field = stringValue(raw.field ?? raw.column) || "id";
  const dir = stringValue(raw.dir ?? raw.direction) === "desc" ? "desc" : "asc";
  // Canonical keys win; aliases mirror the resolved values so the output is
  // never self-contradictory (dir:"asc" + direction:"desc").
  return { ...raw, field, dir, column: field, direction: dir };
}

function normalizeColumns(input: unknown): ColumnSchema[] {
  if (Array.isArray(input)) return input.map((c) => normalizeColumn("", c));
  const raw = asRecord(input);
  return Object.entries(raw).map(([name, c]) => normalizeColumn(name, c));
}

function normalizeColumn(inputName: string, input: unknown): ColumnSchema {
  const raw = typeof input === "string" ? { label: input } : asRecord(input);
  const name = stringValue(raw.name) || stripFieldSuffix(inputName);
  return {
    ...raw,
    name,
    label: stringValue(raw.label),
    type: stringValue(raw.type),
    sortable: raw.sortable === true,
    searchable: raw.searchable === true,
    renderer: stringValue(raw.renderer),
    relation: stringValue(raw.relation ?? raw.nameFrom),
    invisible: raw.invisible === true,
    cssClass: stringValue(raw.cssClass),
    width: stringValue(raw.width),
    format: stringValue(raw.format),
    valueFrom: stringValue(raw.valueFrom),
    select: stringValue(raw.select),
    clickable: raw.clickable === true,
    conditions: raw.conditions as ColumnSchema["conditions"],
    scope: stringValue(raw.scope),
    orderBy: stringValue(raw.orderBy),
    order: stringValue(raw.order),
    nameFrom: stringValue(raw.nameFrom),
    path: stringValue(raw.path),
    currency: stringValue(raw.currency),
    options: normalizeOptions(raw.options),
  };
}

function normalizeFilters(input: unknown): FilterSchema[] {
  if (Array.isArray(input)) return input.map((f) => normalizeFilter("", f));
  const raw = asRecord(input);
  return Object.entries(raw).map(([name, f]) => normalizeFilter(name, f));
}

function normalizeFilter(inputName: string, input: unknown): FilterSchema {
  const raw = asRecord(input);
  return {
    ...raw,
    name: stringValue(raw.name) || stripFieldSuffix(inputName),
    label: stringValue(raw.label),
    type: stringValue(raw.type) || "group",
    model: stringValue(raw.model ?? raw.modelClass),
    modelClass: stringValue(raw.modelClass ?? raw.model),
    labelField: stringValue(raw.labelField ?? raw.nameFrom),
    nameFrom: stringValue(raw.nameFrom ?? raw.labelField),
    valueField: stringValue(raw.valueField),
    options: normalizeOptions(raw.options),
    scope: stringValue(raw.scope),
    default: raw.default,
    conditions: raw.conditions as FilterSchema["conditions"],
    orderBy: stringValue(raw.orderBy),
    order: stringValue(raw.order),
    filters: normalizeFilters(raw.filters),
  };
}

function normalizeFormPage(input: unknown): FormPageConfig | undefined {
  if (input == null) return undefined;
  const raw = asRecord(input);
  return {
    ...raw,
    title: stringValue(raw.title),
    redirect: stringValue(raw.redirect),
    redirectClose: stringValue(raw.redirectClose),
    form: normalizeForm(raw.form),
    customMessages: normalizeCustomMessages(raw.customMessages),
    design: asRecord(raw.design) as FormPageConfig["design"],
    flashSave: stringValue(raw.flashSave),
    flashDelete: stringValue(raw.flashDelete),
    notFound: stringValue(raw.notFound),
    close: raw.close === true,
    refresh: raw.refresh === true,
    context: stringValue(raw.context),
  };
}

function normalizeCustomMessages(input: unknown): ResourceSchema["customMessages"] {
  const raw = asRecord(input);
  return {
    ...raw,
    notFound: stringValue(raw.notFound),
    flashSave: stringValue(raw.flashSave),
    flashDelete: stringValue(raw.flashDelete),
    flashCreate: stringValue(raw.flashCreate ?? raw.flashSave),
    flashUpdate: stringValue(raw.flashUpdate ?? raw.flashSave),
  };
}

function normalizeWidgetType(type: string, raw: Record<string, unknown>): FieldSchema["type"] {
  if (type === "dropdown") return "select";
  if (type === "datepicker") {
    const mode = stringValue(raw.mode);
    if (mode === "time") return "time";
    if (mode === "datetime") return "datetime";
    return "date";
  }
  return type;
}

function normalizeSpan(input: unknown): FieldSchema["span"] {
  const value = stringValue(input);
  // `auto` is a valid contract span; keep it lossless (UI maps auto/adaptive).
  if (value === "left" || value === "right" || value === "full" || value === "adaptive" || value === "auto")
    return value;
  return undefined;
}

function normalizeOptions(input: unknown): Array<SelectOption | string | number> | undefined {
  if (input == null) return undefined;
  if (Array.isArray(input)) return input as Array<SelectOption | string | number>;
  const raw = asRecord(input);
  return Object.entries(raw).map(([value, label]) => {
    if (label != null && typeof label === "object") {
      const opt = label as Record<string, unknown>;
      return {
        value: (opt.value ?? value) as string | number,
        label: stringValue(opt.label) || String(value),
        disabled: opt.disabled === true,
      };
    }
    return { value: value as string, label: String(label ?? value) };
  }) as Array<SelectOption | string | number>;
}

function splitFieldSuffix(name: string): { name: string; suffix: string } {
  const at = name.indexOf("@");
  if (at <= 0) return { name, suffix: "" };
  // October `@update`, `@create`, `@tab`, `@vendor`, `@...` suffixes are stripped; semantics preserved.
  return { name: name.slice(0, at), suffix: name.slice(at) };
}

function stripFieldSuffix(name: string): string {
  return splitFieldSuffix(name).name;
}

export function addRequiredRule(rules: string, required: boolean): string {
  if (!required) return rules;
  if (hasRule(rules, "required")) return rules;
  return rules ? `required|${rules}` : "required";
}

/**
 * October `rules` may be a pipe string or a YAML list. Lists are joined with
 * `|` (the Laravel separator) so `required` is recognized the same way in all
 * adapters; non-scalar entries are ignored.
 */
export function rulesString(input: unknown): string {
  if (typeof input === "string") return input;
  if (!Array.isArray(input)) return "";
  return input
    .map((rule) => (typeof rule === "string" ? rule : typeof rule === "number" ? String(rule) : ""))
    .filter((rule) => rule !== "")
    .join("|");
}

function hasRule(rules: string, rule: string): boolean {
  return rules
    .split("|")
    .map((r) => r.trim().toLowerCase())
    .includes(rule);
}

function asRecord(input: unknown): Record<string, unknown> {
  return input != null && typeof input === "object" && !Array.isArray(input) ? (input as Record<string, unknown>) : {};
}

function stringValue(input: unknown): string {
  return typeof input === "string" ? input : input == null ? "" : String(input);
}

function optionalBool(input: unknown): boolean | undefined {
  if (input === true) return true;
  if (input === false) return false;
  return undefined;
}

function numberValue(input: unknown): number | undefined {
  if (typeof input === "number" && Number.isFinite(input)) return input;
  if (typeof input === "string" && input.trim() !== "" && Number.isFinite(Number(input))) return Number(input);
  return undefined;
}

function arrayOfStrings(input: unknown): string[] | undefined {
  if (!Array.isArray(input)) return undefined;
  return input.map((x) => String(x));
}

function arrayOfNumbers(input: unknown): number[] | undefined {
  if (!Array.isArray(input)) return undefined;
  return input.map((x) => Number(x)).filter((x) => Number.isFinite(x));
}
