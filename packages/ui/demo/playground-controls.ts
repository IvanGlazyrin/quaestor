/**
 * Declarative controls for the widget playground: one list per widget type,
 * each entry editing a FieldSchema path (or a `$`-prefixed playground-only key).
 * React-free on purpose: the playground renders these generically and rebuilds
 * the schema from the current values.
 */
import type { FieldSchema } from "@quaestor/spec";
import { defaultFieldValue } from "@/engines/form/form-schema";
import { normalizeNested } from "@/lib/nested-form";

export type ControlKind =
  "text" | "textarea" | "number" | "boolean" | "select" | "options" | "fields" | "rules" | "note";

export interface ControlChoice {
  value: string;
  label: string;
}

export interface ControlDef {
  /** FieldSchema key (e.g. "placeholder") or a `$`-prefixed playground key. */
  path: string;
  kind: ControlKind;
  label: string;
  hint?: string;
  placeholder?: string;
  /** For kind "select". */
  choices?: ControlChoice[];
  /** For kind "rules": quick snippets, "" clears the rules. */
  presets?: string[];
  initial?: unknown;
}

export type ControlValues = Record<string, unknown>;

/** Playground-only keys: they configure the demo, not the FieldSchema. */
export const SPECIAL_PATHS = {
  error: "$error",
  rows: "$rows",
  mockUpload: "$mockUpload",
  toolbar: "$toolbar",
} as const;

export const WIDGET_TYPES = [
  "text",
  "textarea",
  "number",
  "switch",
  "select",
  "date",
  "repeater",
  "relation",
  "fileupload",
  "richtext",
  "codeeditor",
] as const;

export type PlaygroundWidgetType = (typeof WIDGET_TYPES)[number];

const DATE_VARIANTS: ControlChoice[] = [
  { value: "date", label: "date" },
  { value: "datetime", label: "datetime" },
  { value: "time", label: "time" },
  { value: "daterange", label: "daterange" },
];

const CODE_LANGUAGES: ControlChoice[] = [
  { value: "json", label: "json" },
  { value: "html", label: "html" },
  { value: "sql", label: "sql" },
  { value: "yaml", label: "yaml" },
  { value: "markdown", label: "markdown" },
  { value: "plain", label: "plain" },
];

/** Widget type -> editable options. Declared once, rendered generically. */
export const PLAYGROUND_CONTROLS: Record<PlaygroundWidgetType, ControlDef[]> = {
  text: [
    { path: "label", kind: "text", label: "Label", initial: "Title" },
    { path: "placeholder", kind: "text", label: "Placeholder", initial: "Type something" },
    { path: "default", kind: "text", label: "Default value", initial: "Hello Quaestor" },
    {
      path: "rules",
      kind: "rules",
      label: "Validation rules",
      initial: "required|max:64",
      presets: ["", "required", "required|max:64", "email", "min:3|max:20", "regex:/^[a-z0-9_]+$/"],
    },
    { path: "readonly", kind: "boolean", label: "Read-only", initial: false },
    { path: "disabled", kind: "boolean", label: "Disabled", initial: false },
    {
      path: SPECIAL_PATHS.error,
      kind: "text",
      label: "Forced error",
      hint: "Shown under the field; empty hides it.",
      initial: "",
    },
  ],
  textarea: [
    { path: "placeholder", kind: "text", label: "Placeholder", initial: "Write a few words" },
    { path: "default", kind: "text", label: "Default value", initial: "Schema-driven admin panel." },
    {
      path: "rules",
      kind: "rules",
      label: "Validation rules",
      initial: "max:280",
      presets: ["", "required", "max:280", "required|max:500", "min:10"],
    },
    { path: "readonly", kind: "boolean", label: "Read-only", initial: false },
  ],
  number: [
    { path: "min", kind: "number", label: "Min", initial: 0 },
    { path: "max", kind: "number", label: "Max", initial: 100 },
    { path: "step", kind: "number", label: "Step", initial: 1 },
    { path: "default", kind: "number", label: "Default value", initial: 42 },
    {
      path: "rules",
      kind: "rules",
      label: "Validation rules",
      initial: "integer",
      presets: ["", "integer", "between:0,100", "required|numeric", "min:10"],
    },
  ],
  switch: [
    { path: "default", kind: "boolean", label: "Default value", initial: true },
    { path: "readonly", kind: "boolean", label: "Read-only", initial: false },
    { path: "disabled", kind: "boolean", label: "Disabled", initial: false },
  ],
  select: [
    {
      path: "options",
      kind: "options",
      label: "Options",
      hint: "One `value: label` per line.",
      initial: "open: Open\ndone: Done",
    },
    { path: "emptyOption", kind: "text", label: "Empty option", initial: "All" },
    { path: "placeholder", kind: "text", label: "Placeholder", initial: "Pick a status" },
    { path: "default", kind: "text", label: "Default value", initial: "open" },
  ],
  date: [
    { path: "type", kind: "select", label: "Widget variant", choices: DATE_VARIANTS, initial: "date" },
    { path: "placeholder", kind: "text", label: "Placeholder", initial: "Pick a date" },
    {
      path: "default",
      kind: "text",
      label: "Default value",
      hint: "date: 2026-12-18 · datetime: 2026-12-18T12:30 · time: 12:30 · daterange: 2026-12-01|2026-12-15",
      initial: "2026-12-18",
    },
  ],
  repeater: [
    {
      path: "prompt",
      kind: "text",
      label: "Prompt",
      initial: "Add item",
      hint: "Schema prompt; shown on the add button (the localized label is used when empty).",
    },
    { path: "minItems", kind: "number", label: "Min items", initial: 0 },
    { path: "maxItems", kind: "number", label: "Max items", initial: 5 },
    { path: "sortableItems", kind: "boolean", label: "Sortable items", initial: true },
    {
      path: "form",
      kind: "fields",
      label: "Row fields",
      hint: "One `name: type` per line; any registered widget type.",
      initial: "name: text\nqty: number",
    },
    { path: SPECIAL_PATHS.rows, kind: "number", label: "Starting rows", initial: 1 },
  ],
  relation: [
    {
      path: "options",
      kind: "options",
      label: "Options",
      hint: "One `value: label` per line.",
      initial: "1: Alice\n2: Bob\n3: Carol",
    },
    { path: "multiple", kind: "boolean", label: "Multiple", initial: false },
    {
      path: "labelField",
      kind: "text",
      label: "Label field",
      hint: "Used by the server to build options; the preview keeps its own options.",
      initial: "name",
    },
    {
      path: "valueField",
      kind: "text",
      label: "Value field",
      hint: "Used by the server to build options; the preview keeps its own options.",
      initial: "id",
    },
    { path: "disabled", kind: "boolean", label: "Disabled", initial: false },
  ],
  fileupload: [
    {
      path: "mode",
      kind: "select",
      label: "Mode",
      choices: [
        { value: "single", label: "single" },
        { value: "multiple", label: "multiple" },
        { value: "image", label: "image" },
      ],
      initial: "single",
    },
    { path: "accept", kind: "text", label: "Accept", initial: ".pdf,.png" },
    { path: "maxSize", kind: "number", label: "Max size (KB)", initial: 5120 },
    {
      path: SPECIAL_PATHS.mockUpload,
      kind: "text",
      label: "Mock upload response",
      hint: "Path returned by the intercepted upload request. Image mode swaps in a sample image when this is not a data URI.",
      initial: "/uploads/mock-file.pdf",
    },
  ],
  richtext: [
    { path: "default", kind: "textarea", label: "Initial HTML", initial: "<p>Hello <strong>Quaestor</strong></p>" },
    { path: "readonly", kind: "boolean", label: "Read-only", initial: false },
    {
      path: SPECIAL_PATHS.toolbar,
      kind: "text",
      label: "Toolbar buttons",
      hint: "Comma-separated: bold, italic, strike, bulletList, orderedList, blockquote, codeBlock, undo, redo. Unknown names are ignored; empty keeps the default (all).",
      initial: "bold, italic, strike, bulletList, orderedList, blockquote, codeBlock, undo, redo",
    },
  ],
  codeeditor: [
    { path: "language", kind: "select", label: "Language", choices: CODE_LANGUAGES, initial: "yaml" },
    {
      path: "default",
      kind: "textarea",
      label: "Initial code",
      initial: "resource: todos\nfields:\n  title: { type: text }",
    },
    { path: "placeholder", kind: "text", label: "Placeholder", initial: "Write code" },
  ],
};

export function isPlaygroundWidgetType(type: string): type is PlaygroundWidgetType {
  return (WIDGET_TYPES as readonly string[]).includes(type);
}

export function controlsFor(type: string): ControlDef[] {
  return isPlaygroundWidgetType(type) ? PLAYGROUND_CONTROLS[type] : PLAYGROUND_CONTROLS.text;
}

/** Initial control values for a widget type. */
export function initialControlValues(type: string): ControlValues {
  const values: ControlValues = {};
  for (const def of controlsFor(type)) values[def.path] = def.initial ?? "";
  return values;
}

/**
 * Rebuild the FieldSchema from the current control values.
 * `$`-prefixed keys are playground-only and skipped here.
 */
export function buildSchema(type: string, values: ControlValues): FieldSchema {
  const schema: FieldSchema = { type };
  for (const def of controlsFor(type)) {
    if (def.path.startsWith("$")) continue;
    const value = values[def.path];
    switch (def.kind) {
      case "options":
        schema.options = parseOptions(String(value ?? ""));
        break;
      case "fields":
        schema.form = parseFields(String(value ?? ""));
        break;
      case "boolean":
        schema[def.path] = Boolean(value);
        break;
      case "number": {
        if (value === "" || value == null) break;
        const numeric = Number(value);
        if (Number.isFinite(numeric)) schema[def.path] = numeric;
        break;
      }
      case "note":
        break;
      default: {
        const text = String(value ?? "");
        if (text === "" && def.path !== "default") break;
        schema[def.path] = text;
      }
    }
  }

  if (type === "repeater") {
    const rows = Number(values[SPECIAL_PATHS.rows] ?? 0);
    if (rows > 0) {
      const nested = normalizeNested(schema.form);
      schema.default = Array.from({ length: rows }, (_, index) => rowDefaults(nested, index));
    }
  }

  if (type === "richtext") {
    const toolbar = parseToolbar(String(values[SPECIAL_PATHS.toolbar] ?? ""));
    if (toolbar.length > 0) schema.props = { ...(schema.props ?? {}), toolbar };
  }
  return schema;
}

/** Initial RHF value for the previewed field. */
export function startingValue(schema: FieldSchema): unknown {
  if (schema.type === "relation" && schema.multiple) return [];
  if (schema.type === "fileupload" && schema.mode === "multiple") return [];
  return defaultFieldValue(schema);
}

/** `value: label` lines -> October-style options map. */
export function parseOptions(raw: string): Record<string, string> {
  const out: Record<string, string> = {};
  for (const line of raw.split("\n")) {
    const trimmed = line.trim();
    if (!trimmed) continue;
    const sep = trimmed.indexOf(":");
    if (sep === -1) {
      out[trimmed] = trimmed;
      continue;
    }
    const key = trimmed.slice(0, sep).trim();
    if (!key) continue;
    out[key] = trimmed.slice(sep + 1).trim();
  }
  return out;
}

/** Comma/whitespace separated toolbar names -> list (blanks dropped). */
export function parseToolbar(raw: string): string[] {
  return raw
    .split(/[,\s]+/)
    .map((name) => name.trim())
    .filter(Boolean);
}

/** `name: type` lines -> nested form fields. */
export function parseFields(raw: string): Record<string, FieldSchema> {
  const out: Record<string, FieldSchema> = {};
  for (const line of raw.split("\n")) {
    const trimmed = line.trim();
    if (!trimmed) continue;
    const [name, type = "text"] = trimmed.split(":").map((part) => part.trim());
    if (!name) continue;
    out[name] = { type: type || "text", label: capitalize(name) };
  }
  return out;
}

function rowDefaults(nested: Array<[string, FieldSchema]>, index: number): Record<string, unknown> {
  const row: Record<string, unknown> = {};
  for (const [name, field] of nested) {
    if (field.default !== undefined) {
      row[name] = field.default;
      continue;
    }
    switch (field.type) {
      case "number":
        row[name] = index + 1;
        break;
      case "switch":
      case "checkbox":
        row[name] = index % 2 === 0;
        break;
      case "text":
        row[name] = `${field.label ?? capitalize(name)} ${index + 1}`;
        break;
      default:
        row[name] = defaultFieldValue(field);
    }
  }
  return row;
}

function capitalize(value: string): string {
  return value.charAt(0).toUpperCase() + value.slice(1);
}
