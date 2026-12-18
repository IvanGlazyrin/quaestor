/** Built-in basic widgets backed by shadcn/ui controls. */
import { X } from "lucide-react";
import { Input } from "@/components/ui/input";
import { Button } from "@/components/ui/button";
import { Textarea } from "@/components/ui/textarea";
import { Switch } from "@/components/ui/switch";
import { Checkbox } from "@/components/ui/checkbox";
import { RadioGroup, RadioGroupItem } from "@/components/ui/radio-group";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import type { WidgetProps } from "./widget-registry";
import type { SelectOption } from "@quaestor/spec";
import { normalizeOptions } from "@/lib/options";
import { useT } from "@/lib/i18n";

export function TextWidget({ value, onChange, onBlur, schema, disabled, readonly, name }: WidgetProps<string>) {
  return (
    <Input
      id={name}
      name={name}
      value={value ?? ""}
      placeholder={schema.placeholder}
      disabled={disabled}
      readOnly={readonly}
      onChange={(e) => onChange(e.target.value)}
      onBlur={onBlur}
    />
  );
}

/** Email input (`type="email"`), same contract as text. */
export function EmailWidget({ value, onChange, onBlur, schema, disabled, readonly, name }: WidgetProps<string>) {
  return (
    <Input
      id={name}
      name={name}
      type="email"
      value={value ?? ""}
      placeholder={schema.placeholder}
      disabled={disabled}
      readOnly={readonly}
      onChange={(e) => onChange(e.target.value)}
      onBlur={onBlur}
    />
  );
}

/** URL input (`type="url"`), same contract as text. */
export function UrlWidget({ value, onChange, onBlur, schema, disabled, readonly, name }: WidgetProps<string>) {
  return (
    <Input
      id={name}
      name={name}
      type="url"
      value={value ?? ""}
      placeholder={schema.placeholder}
      disabled={disabled}
      readOnly={readonly}
      onChange={(e) => onChange(e.target.value)}
      onBlur={onBlur}
    />
  );
}

export function PasswordWidget({ value, onChange, onBlur, schema, disabled, readonly, name }: WidgetProps<string>) {
  return (
    <Input
      id={name}
      name={name}
      type="password"
      value={value ?? ""}
      placeholder={schema.placeholder}
      disabled={disabled}
      readOnly={readonly}
      onChange={(e) => onChange(e.target.value)}
      onBlur={onBlur}
    />
  );
}

export function TextareaWidget({ value, onChange, onBlur, schema, disabled, readonly, name }: WidgetProps<string>) {
  return (
    <Textarea
      id={name}
      name={name}
      value={value ?? ""}
      placeholder={schema.placeholder}
      disabled={disabled}
      readOnly={readonly}
      onChange={(e) => onChange(e.target.value)}
      onBlur={onBlur}
    />
  );
}

export function NumberWidget({
  value,
  onChange,
  onBlur,
  schema,
  disabled,
  readonly,
  name,
}: WidgetProps<number | string>) {
  return (
    <Input
      name={name}
      type="number"
      id={name}
      value={value ?? ""}
      min={schema.min}
      max={schema.max}
      step={schema.step}
      placeholder={schema.placeholder}
      disabled={disabled}
      readOnly={readonly}
      onChange={(e) => {
        const v = e.target.value;
        onChange(v === "" ? "" : Number(v));
      }}
      onBlur={onBlur}
    />
  );
}

export function SwitchWidget({ value, onChange, schema, disabled, readonly, name }: WidgetProps<boolean>) {
  return (
    <Switch
      id={name}
      name={name}
      checked={Boolean(value)}
      disabled={disabled || readonly}
      onCheckedChange={(c) => onChange(c)}
      aria-label={schema.label ?? name}
    />
  );
}

export function CheckboxWidget({ value, onChange, schema, disabled, readonly, name }: WidgetProps<boolean>) {
  return (
    <div className="flex items-center gap-2">
      <Checkbox
        id={name}
        name={name}
        checked={Boolean(value)}
        disabled={disabled || readonly}
        onCheckedChange={(c) => onChange(c === true)}
        aria-label={schema.label ?? name}
      />
      {schema.comment && <span className="text-sm text-muted-foreground">{schema.comment}</span>}
    </div>
  );
}

export function HiddenWidget({ value, name }: WidgetProps) {
  return <input type="hidden" name={name} value={value == null ? "" : String(value)} readOnly />;
}

// normalizeOptions imported from @/lib/options (shared)

/** Radix forbids an empty SelectItem value; the empty option renders under this sentinel. */
export const EMPTY_SELECT_VALUE = "__empty__";

/** Prepend the configured empty option (Radix-safe list). */
export function withEmptyOption(opts: SelectOption[], emptyOption?: string): SelectOption[] {
  if (!emptyOption) return opts;
  return [{ value: "", label: emptyOption }, ...opts];
}

export function SelectWidget({
  value,
  onChange,
  schema,
  disabled,
  readonly,
  name,
  options,
}: WidgetProps<string | number>) {
  const t = useT();
  const opts = withEmptyOption(normalizeOptions(schema, options), schema.emptyOption);
  const selected = value == null || value === "" ? (schema.emptyOption ? EMPTY_SELECT_VALUE : "") : String(value);
  const hasValue = value != null && value !== "";
  const select = (
    <Select
      name={name}
      value={selected}
      disabled={disabled || readonly}
      onValueChange={(v) => onChange(v === EMPTY_SELECT_VALUE ? "" : v)}
    >
      <SelectTrigger id={name} className="w-full">
        <SelectValue placeholder={schema.placeholder ?? t("common.choose")} />
      </SelectTrigger>
      <SelectContent>
        {opts.map((o) => (
          <SelectItem
            key={String(o.value)}
            value={o.value === "" ? EMPTY_SELECT_VALUE : String(o.value)}
            disabled={o.disabled}
          >
            {o.label}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
  // The empty option is the way back to empty when configured; otherwise
  // offer an explicit clear control so a picked value is never a dead end.
  if (!hasValue || schema.emptyOption || disabled || readonly) return select;
  return (
    <div className="flex items-center gap-1">
      <div className="min-w-0 flex-1">{select}</div>
      <Button type="button" variant="ghost" size="icon" aria-label={t("common.remove")} onClick={() => onChange("")}>
        <X className="size-4" />
      </Button>
    </div>
  );
}

export function RadioWidget({
  value,
  onChange,
  schema,
  disabled,
  readonly,
  name,
  options,
}: WidgetProps<string | number>) {
  const opts = normalizeOptions(schema, options);
  return (
    <RadioGroup
      name={name}
      value={value == null ? "" : String(value)}
      disabled={disabled || readonly}
      onValueChange={(v) => onChange(v)}
    >
      {opts.map((o) => (
        <div key={String(o.value)} className="flex items-center gap-2">
          <RadioGroupItem value={String(o.value)} id={`${name}-${o.value}`} disabled={o.disabled} />
          <Label htmlFor={`${name}-${o.value}`}>{o.label}</Label>
        </div>
      ))}
    </RadioGroup>
  );
}

/** Fallback custom widget placeholder when none registered. */
export function CustomFallbackWidget({ value, name, schema }: WidgetProps) {
  return (
    <div className="rounded-md border border-dashed p-3 text-sm text-muted-foreground">
      Custom widget <code>{schema.widget ?? schema.type}</code> not registered.
      <input type="hidden" name={name} value={value == null ? "" : String(value)} readOnly />
    </div>
  );
}
