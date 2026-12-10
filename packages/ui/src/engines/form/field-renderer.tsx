/** Renders a single schema field via React Hook Form + WidgetRegistry. */
import { Controller, useWatch, type Control } from "react-hook-form";
import { Field, FieldLabel, FieldDescription, FieldError } from "@/components/ui/field";
import { widgetRegistry } from "@/widgets/widget-registry";
import { isFieldVisible, isFieldEnabled, getterFrom } from "@/lib/conditional";
import { humanize } from "@/lib/format";
import { isRequired } from "@/lib/rules";
import { schemaOptions } from "@/lib/options";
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
  const { name, schema, control, error, disabled, uploadUrl, resourceName, relationOptions, onRelationSearch, renderRelationManager, bare } = props;

  // Watch whole form to evaluate conditional visibility.
  const values = (useWatch({ control }) ?? {}) as Record<string, unknown>;
  // Scope dependsOn/trigger resolution to sibling fields within the same repeater row when possible.
  const scopedGetter = makeScopedGetter(name, values);

  if (!isFieldVisible(schema, scopedGetter)) return null;

  const enabled = isFieldEnabled(schema, scopedGetter) && !disabled;
  const Widget = widgetRegistry.resolve(schema);
  const label = schema.label ?? humanize(name);
  const message = error ?? extractMessage(props.rhfError);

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
    <div className="text-sm text-destructive">Unknown widget: {schema.type}</div>
  );

  if (bare) return renderedControl;

  return (
    <Field className={spanClass} data-invalid={Boolean(message)}>
      {schema.type !== "hidden" && (
        <FieldLabel htmlFor={name}>
          {label}
          {(schema.required || isRequired(schema.rules)) && <span className="text-destructive"> *</span>}
        </FieldLabel>
      )}
      {renderedControl}
      {schema.hint && <FieldDescription>{schema.hint}</FieldDescription>}
      {message && <FieldError>{message}</FieldError>}
    </Field>
  );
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
