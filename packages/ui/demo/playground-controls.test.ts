/**
 * Pure helpers behind the widget playground (N6): they rebuild a FieldSchema
 * from control values, so regressions silently break the docs demo.
 */
import { describe, it, expect } from "vitest";
import {
  PLAYGROUND_CONTROLS,
  SPECIAL_PATHS,
  WIDGET_TYPES,
  buildSchema,
  controlsFor,
  initialControlValues,
  isPlaygroundWidgetType,
  parseFields,
  parseOptions,
  parseToolbar,
  startingValue,
} from "./playground-controls";

describe("parseOptions", () => {
  it("parses `value: label` lines into an October-style map", () => {
    expect(parseOptions("open: Open\ndone: Done")).toEqual({ open: "Open", done: "Done" });
  });

  it("keeps a line without a separator as its own label", () => {
    expect(parseOptions("draft")).toEqual({ draft: "draft" });
  });

  it("trims both sides and skips blank lines", () => {
    expect(parseOptions("\n  a : A  \n\n")).toEqual({ a: "A" });
  });

  it("ignores an option with an empty key", () => {
    expect(parseOptions(": orphan\nok: Ok")).toEqual({ ok: "Ok" });
  });

  it("keeps the last duplicate", () => {
    expect(parseOptions("a: first\na: second")).toEqual({ a: "second" });
  });

  it("returns an empty map for empty input", () => {
    expect(parseOptions("")).toEqual({});
  });
});

describe("parseFields", () => {
  it("parses `name: type` lines and falls back to text", () => {
    expect(parseFields("name: text\nqty: number\nflag")).toEqual({
      name: { type: "text", label: "Name" },
      qty: { type: "number", label: "Qty" },
      flag: { type: "text", label: "Flag" },
    });
  });

  it("falls back to text for an empty type", () => {
    expect(parseFields("title:")).toEqual({ title: { type: "text", label: "Title" } });
  });

  it("skips blank lines and empty names", () => {
    expect(parseFields("\n: text\n ok : switch \n")).toEqual({ ok: { type: "switch", label: "Ok" } });
  });

  it("returns an empty map for empty input", () => {
    expect(parseFields("")).toEqual({});
  });
});

describe("parseToolbar", () => {
  it("splits on commas and whitespace and drops blanks", () => {
    expect(parseToolbar("bold, italic  strike,bulletList")).toEqual(["bold", "italic", "strike", "bulletList"]);
  });

  it("returns an empty list for empty input", () => {
    expect(parseToolbar("")).toEqual([]);
    expect(parseToolbar(" ,  ")).toEqual([]);
  });
});

describe("buildSchema", () => {
  it("builds a text schema from its controls and skips playground-only keys", () => {
    const schema = buildSchema("text", initialControlValues("text"));
    expect(schema).toMatchObject({
      type: "text",
      label: "Title",
      placeholder: "Type something",
      default: "Hello Quaestor",
      rules: "required|max:64",
      readonly: false,
      disabled: false,
    });
    expect(schema).not.toHaveProperty(SPECIAL_PATHS.error);
  });

  it("converts number controls and drops empty or non-numeric values", () => {
    const schema = buildSchema("number", { min: "0", max: "", step: "abc", default: "42" });
    expect(schema.min).toBe(0);
    expect(schema.default).toBe(42);
    expect(schema).not.toHaveProperty("max");
    expect(schema).not.toHaveProperty("step");
  });

  it("parses select options and repeater row fields", () => {
    const select = buildSchema("select", { options: "open: Open\ndone: Done", default: "open" });
    expect(select.options).toEqual({ open: "Open", done: "Done" });

    const repeater = buildSchema("repeater", { form: "name: text\nqty: number", [SPECIAL_PATHS.rows]: 2 });
    expect(repeater.form).toEqual({
      name: { type: "text", label: "Name" },
      qty: { type: "number", label: "Qty" },
    });
    expect(repeater.default).toEqual([
      { name: "Name 1", qty: 1 },
      { name: "Name 2", qty: 2 },
    ]);
  });

  it("keeps an intentionally empty default but drops other empty text", () => {
    const schema = buildSchema("text", { default: "", label: "" });
    expect(schema.default).toBe("");
    expect(schema).not.toHaveProperty("label");
  });

  it("writes boolean controls even when false", () => {
    expect(buildSchema("text", { readonly: false }).readonly).toBe(false);
  });

  it("lets the date variant control override the widget type", () => {
    expect(buildSchema("date", { type: "datetime" }).type).toBe("datetime");
  });

  it("maps the richtext toolbar control into schema.props.toolbar", () => {
    const schema = buildSchema("richtext", { [SPECIAL_PATHS.toolbar]: "bold, italic" });
    expect(schema.props).toEqual({ toolbar: ["bold", "italic"] });
  });

  it("omits richtext props when the toolbar control is empty", () => {
    expect(buildSchema("richtext", { [SPECIAL_PATHS.toolbar]: "" }).props).toBeUndefined();
  });

  it("writes the repeater prompt control into the schema", () => {
    expect(buildSchema("repeater", { prompt: "Add row", form: "name: text" }).prompt).toBe("Add row");
  });
});

describe("startingValue", () => {
  it("uses [] for multi-value widgets", () => {
    expect(startingValue({ type: "relation", multiple: true })).toEqual([]);
    expect(startingValue({ type: "fileupload", mode: "multiple" })).toEqual([]);
  });

  it("falls back to the widget empty value", () => {
    expect(startingValue({ type: "number" })).toBeNull();
    expect(startingValue({ type: "switch" })).toBe(false);
    expect(startingValue({ type: "repeater" })).toEqual([]);
    expect(startingValue({ type: "text" })).toBe("");
  });

  it("prefers the schema default", () => {
    expect(startingValue({ type: "text", default: "hi" })).toBe("hi");
    expect(startingValue({ type: "number", default: 7 })).toBe(7);
  });
});

describe("initialControlValues / controlsFor", () => {
  it("returns one entry per control of a widget, in declaration order", () => {
    const values = initialControlValues("text");
    expect(Object.keys(values)).toEqual(PLAYGROUND_CONTROLS.text.map((def) => def.path));
    expect(values.label).toBe("Title");
    expect(values[SPECIAL_PATHS.error]).toBe("");
  });

  it("covers every widget type", () => {
    for (const type of WIDGET_TYPES) {
      expect(Object.keys(initialControlValues(type))).toHaveLength(PLAYGROUND_CONTROLS[type].length);
    }
  });

  it("falls back to the text controls for an unknown widget", () => {
    expect(initialControlValues("unknown")).toEqual(initialControlValues("text"));
    expect(controlsFor("unknown")).toBe(PLAYGROUND_CONTROLS.text);
    expect(isPlaygroundWidgetType("select")).toBe(true);
    expect(isPlaygroundWidgetType("unknown")).toBe(false);
  });

  it("exposes the richtext toolbar as an editable text control", () => {
    const def = PLAYGROUND_CONTROLS.richtext.find((control) => control.path === SPECIAL_PATHS.toolbar);
    expect(def?.kind).toBe("text");
  });
});
