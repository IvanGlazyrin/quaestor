/** October CMS-compatible widgets not covered by basic/extra widgets. */
import { useState } from "react";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Button } from "@/components/ui/button";
import type { WidgetProps } from "./widget-registry";

export function SectionWidget({ schema, name }: WidgetProps) {
  return (
    <section data-field={name} className="md:col-span-2 border-t pt-3">
      {schema.label && <h3 className="text-sm font-semibold">{schema.label}</h3>}
      {schema.comment && <p className="text-sm text-muted-foreground">{schema.comment}</p>}
    </section>
  );
}

export function PartialWidget({ value, name, schema }: WidgetProps) {
  const registered = typeof schema.html === "string" ? schema.html : "";
  return (
    <div data-partial={stringValue(schema.path)} data-name={name} className="rounded border p-3 text-sm">
      {registered ? <span>{registered}</span> : <span className="text-muted-foreground">Partial: {stringValue(schema.path) || schema.widget || name}</span>}
      <input type="hidden" name={name} value={value == null ? "" : String(value)} readOnly />
    </div>
  );
}

export function CheckboxListWidget({ value, onChange, schema, disabled, readonly, name, options }: WidgetProps<string[]>) {
  const selected = Array.isArray(value) ? value.map(String) : value ? [String(value)] : [];
  const opts = options ?? schemaOptions(schema);
  return (
    <div className="space-y-2" data-name={name}>
      {opts.map((o) => {
        const v = String(o.value);
        return (
          <label key={v} className="flex items-center gap-2 text-sm">
            <Checkbox
              checked={selected.includes(v)}
              disabled={disabled || readonly}
              onCheckedChange={(checked) => {
                if (checked === true) onChange([...selected, v]);
                else onChange(selected.filter((x) => x !== v));
              }}
            />
            {o.label}
          </label>
        );
      })}
    </div>
  );
}

export function BalloonSelectorWidget(props: WidgetProps<string[]>) {
  return <CheckboxListWidget {...props} />;
}

export function HintWidget({ schema }: WidgetProps) {
  return <div className="rounded border p-3 text-sm text-muted-foreground">{schema.hint ?? schema.comment ?? schema.label}</div>;
}

export function HtmlWidget({ value, schema }: WidgetProps) {
  return <div data-html>{String(value ?? schema.html ?? "")}</div>;
}

export function ButtonWidget({ schema, disabled }: WidgetProps) {
  const label = schema.label ?? schema.prompt ?? "Button";
  const href = typeof schema.attributes?.href === "string" ? schema.attributes.href : "";
  if (href) {
    return (
      <Button asChild variant="outline">
        <a href={href}>{label}</a>
      </Button>
    );
  }
  return <Button type="button" disabled={disabled}>{label}</Button>;
}

export function AttachWidget({ value, onChange, schema, disabled, readonly, name }: WidgetProps) {
  const [pending, setPending] = useState<File | null>(null);
  return (
    <div className="space-y-2" data-attach={stringValue(schema.relation ?? schema.name)}>
      <Input
        name={name}
        type="file"
        accept={schema.accept}
        disabled={disabled || readonly}
        onChange={(e) => {
          const file = e.target.files?.[0] ?? null;
          setPending(file);
          if (file) onChange(file.name);
        }}
      />
      {pending && <span className="text-sm text-muted-foreground">{pending.name}</span>}
      <input type="hidden" name={`${name}_existing`} value={value == null ? "" : String(value)} readOnly />
    </div>
  );
}

function schemaOptions(schema: WidgetProps["schema"]) {
  const raw = schema.options ?? [];
  if (Array.isArray(raw)) return raw.map((o) => typeof o === "string" || typeof o === "number" ? { value: o, label: String(o) } : o);
  return Object.entries(raw).map(([value, label]) => ({ value, label: String(label ?? value) }));
}

function stringValue(input: unknown): string {
  return typeof input === "string" ? input : input == null ? "" : String(input);
}
