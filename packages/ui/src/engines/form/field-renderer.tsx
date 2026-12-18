/** Renders a single schema field via React Hook Form + WidgetRegistry. */
import { useEffect, useRef } from "react";
import { Controller, useWatch, type Control } from "react-hook-form";
import { Field, FieldLabel, FieldDescription, FieldError } from "@/components/ui/field";
import { widgetRegistry } from "@/widgets/widget-registry";
import { isFieldVisible, isFieldEnabled, getterFrom } from "@/lib/conditional";
import { humanize } from "@/lib/format";
import { isRequired } from "@/lib/rules";
import { schemaOptions } from "@/lib/options";
import { useT } from "@/lib/i18n";
import type { FieldSchema, SelectOption } from "@quaestor/spec";

export interface FieldRendererProps {
  name: string;
  schema: FieldSchema;
  control: Control;
  /** Server-side / resolver error message. */
  error?: string;
  /** RHF error object (nested). */
  rhfError?: unknown;
  disabled?: boolean;
  uploadUrl?: string;
  /** Resource name, forwarded to upload widgets for permission scoping. */
  resourceName?: string;
  relationOptions?: SelectOption[];
  onRelationSearch?: (query: string) => Promise<SelectOption[]>;
  renderRelationManager?: (name: string, schema: FieldSchema) => React.ReactNode;
  /** Render without outer Field wrapper (used inside repeater rows). */
  bare?: boolean;
}

export function FieldRenderer(props: FieldRendererProps) {
  const {
    name,
    schema,
    control,
    error,
    disabled,
    uploadUrl,
    resourceName,
    relationOptions,
    onRelationSearch,
    renderRelationManager,
    bare,
  } = props;
  const t = useT();

  // Watch whole form to evaluate conditional visibility.
  const values = (useWatch({ control }) ?? {}) as Record<string, unknown>;
  // Scope dependsOn/trigger resolution to sibling fields within the same repeater row when possible.
  const scopedGetter = makeScopedGetter(name, values);
  const visible = isFieldVisible(schema, scopedGetter);

  const fieldRef = useRef<HTMLDivElement>(null);
  const message = error ?? extractMessage(props.rhfError);
  const errorId = message ? `${name}-error` : undefined;
  const hintId = schema.hint ? `${name}-description` : undefined;

  // Widgets own their controls, so tie the error/hint to the rendered control
  // here: find it in the field (by id, else the first control-like element) and
  // mirror the state onto it. Covers widgets whose control carries no id.
  // Container widgets render many controls: claiming the first one (e.g. the
  // repeater's add button) would let the outer <label> override its name.
  useEffect(() => {
    const root = fieldRef.current;
    if (!root || !visible || CONTAINER_WIDGETS.has(schema.type)) return;
    const control = findControl(root, name);
    if (!control) return;
    if (!control.id) control.id = name;
    if (message) control.setAttribute("aria-invalid", "true");
    else control.removeAttribute("aria-invalid");
    const describedBy = [hintId, errorId].filter(Boolean).join(" ");
    if (describedBy) control.setAttribute("aria-describedby", describedBy);
    else control.removeAttribute("aria-describedby");
  }, [name, visible, message, errorId, hintId, schema.type]);

  if (!visible) return null;

  const enabled = isFieldEnabled(schema, scopedGetter) && !disabled;
  const Widget = widgetRegistry.resolve(schema);
  const label = schema.label ?? humanize(name);

  const spanClass = spanToClass(schema.span);

  const renderedControl = Widget ? (
    <Controller
      name={name}
      control={control}
      render={({ field }) => (
        <Widget
          name={name}
          value={field.value}
          onChange={field.onChange}
          onBlur={field.onBlur}
          schema={schema}
          disabled={!enabled}
          readonly={schema.readonly || schema.readOnly}
          error={message}
          control={control}
          options={relationOptions ?? schemaOptions(schema)}
          // note: widgets normalize again via normalizeOptions
          uploadUrl={uploadUrl}
          resourceName={resourceName}
          onRelationSearch={onRelationSearch}
          renderRelationManager={schema.relationManager ? () => renderRelationManager?.(name, schema) : undefined}
        />
      )}
    />
  ) : (
    <div className="text-sm text-destructive">{t("form.unknownWidget", { type: schema.type })}</div>
  );

  if (bare) return renderedControl;

  return (
    <Field ref={fieldRef} className={spanClass} data-invalid={Boolean(message)}>
      {schema.type !== "hidden" && (
        <FieldLabel htmlFor={name}>
          {label}
          {(schema.required || isRequired(schema.rules)) && <span className="text-destructive"> *</span>}
        </FieldLabel>
      )}
      {renderedControl}
      {schema.hint && <FieldDescription id={hintId}>{schema.hint}</FieldDescription>}
      {message && <FieldError id={errorId}>{message}</FieldError>}
    </Field>
  );
}

/** Widgets that render many controls (outer label must not claim one of them). */
const CONTAINER_WIDGETS = new Set(["repeater", "nestedform", "taglist"]);

/** Elements that can represent a widget's control when it has no id. */
const CONTROL_SELECTOR = [
  "[role=slider]",
  "[role=combobox]",
  "[role=radiogroup]",
  "[role=group]",
  "[role=switch]",
  "[role=checkbox]",
  "[role=radio]",
  "[role=spinbutton]",
  "[role=textbox]",
  "[role=progressbar]",
  "input:not([type=hidden])",
  "textarea",
  "select",
  "button",
  "[contenteditable=true]",
].join(",");

/** Prefer the element labelled with the field name; else the first control. */
function findControl(root: HTMLElement, name: string): HTMLElement | null {
  const byId = Array.from(root.querySelectorAll<HTMLElement>("[id]")).find((el) => el.id === name);
  return byId ?? root.querySelector<HTMLElement>(CONTROL_SELECTOR);
}

function spanToClass(span?: string): string {
  switch (span) {
    case "left":
      return "md:col-span-1";
    case "right":
      return "md:col-span-1";
    case "full":
      return "md:col-span-2";
    case "auto":
    case "adaptive":
      return "md:col-span-2"; // injects toolbar buttons in document mode; safe fallback
    default:
      return "md:col-span-2";
  }
}

// isRequired + schemaOptions reuse shared implementations (@/lib/rules, @/lib/options)

function extractMessage(err: unknown): string | undefined {
  if (!err) return undefined;
  if (typeof err === "string") return err;
  if (typeof err === "object" && err !== null && "message" in err) {
    const m = (err as { message?: unknown }).message;
    if (typeof m === "string") return m;
  }
  return undefined;
}

/** Scope sibling resolution for dependsOn/trigger inside repeater rows. */
function makeScopedGetter(name: string, values: Record<string, unknown>) {
  const parts = name.split(".");
  const parentPath = parts.slice(0, -1).join(".");
  return (n: string): unknown => {
    const flat = getterFrom(values);
    // try sibling within same parent first
    if (parentPath) {
      const sibling = flat(`${parentPath}.${n}`);
      if (sibling !== undefined) return sibling;
    }
    return flat(n);
  };
}
