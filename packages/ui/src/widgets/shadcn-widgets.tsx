/** Modern shadcn-based widgets: autocomplete, slider, otp, segmented, progress. */
import { useState } from "react";
import { Check, ChevronsUpDown } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import { Progress } from "@/components/ui/progress";
import { Command, CommandEmpty, CommandGroup, CommandInput, CommandItem, CommandList } from "@/components/ui/command";
import { Slider } from "@/components/ui/slider";
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";
import { InputOTP, InputOTPGroup, InputOTPSlot } from "@/components/ui/input-otp";
import { cn } from "@/lib/utils";
import { useT } from "@/lib/i18n";
import { normalizeOptions } from "@/lib/options";
import { withEmptyOption } from "./basic-widgets";
import type { WidgetProps } from "./widget-registry";

/** Searchable select (combobox) for long option lists. */
export function AutocompleteWidget({
  value,
  onChange,
  schema,
  disabled,
  readonly,
  name,
  options,
}: WidgetProps<string | number>) {
  const [open, setOpen] = useState(false);
  const t = useT();
  const opts = withEmptyOption(normalizeOptions(schema, options), schema.emptyOption);
  const selected = opts.find((o) => String(o.value) === String(value ?? ""));
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <Button
          type="button"
          id={name}
          name={name}
          variant="outline"
          role="combobox"
          aria-expanded={open}
          disabled={disabled || readonly}
          className="w-full justify-between font-normal"
        >
          <span className={cn("truncate", !selected && "text-muted-foreground")}>
            {selected ? selected.label : (schema.placeholder ?? t("common.choose"))}
          </span>
          <ChevronsUpDown className="ml-2 size-4 shrink-0 opacity-50" />
        </Button>
      </PopoverTrigger>
      <PopoverContent className="w-[var(--radix-popover-trigger-width)] p-0" align="start">
        <Command>
          <CommandInput placeholder={t("common.searchPlaceholder")} />
          <CommandList>
            <CommandEmpty>{t("common.notFound")}</CommandEmpty>
            <CommandGroup>
              {opts.map((o) => (
                <CommandItem
                  key={String(o.value)}
                  value={`${o.label} ${o.value}`}
                  disabled={o.disabled}
                  onSelect={() => {
                    onChange(o.value);
                    setOpen(false);
                  }}
                >
                  <Check
                    className={cn("mr-2 size-4", String(o.value) === String(value ?? "") ? "opacity-100" : "opacity-0")}
                  />
                  {o.label}
                </CommandItem>
              ))}
            </CommandGroup>
          </CommandList>
        </Command>
      </PopoverContent>
    </Popover>
  );
}

/** Range slider with a numeric readout; honors min/max/step from the schema. */
export function SliderWidget({ value, onChange, schema, disabled, readonly, name }: WidgetProps<number | string>) {
  const min = schema.min ?? 0;
  const max = schema.max ?? 100;
  const step = schema.step ?? 1;
  const num = typeof value === "number" ? value : Number(value);
  const current = Number.isFinite(num) ? num : min;
  return (
    <div className="flex items-center gap-3" data-name={name}>
      <Slider
        className="flex-1"
        min={min}
        max={max}
        step={step}
        value={[current]}
        disabled={disabled || readonly}
        onValueChange={([v]) => onChange(v)}
        aria-label={schema.label ?? name}
      />
      <span className="w-10 text-right text-sm tabular-nums text-muted-foreground">{current}</span>
    </div>
  );
}

/** Read-only progress display of a 0-100 value; out-of-range input is clamped. */
export function ProgressWidget({ value, schema, name }: WidgetProps<number | string>) {
  const num = typeof value === "number" ? value : Number(value);
  const clamped = Number.isFinite(num) ? Math.min(100, Math.max(0, num)) : 0;
  return (
    <div className="space-y-1.5" data-name={name}>
      <div className="flex items-center justify-between gap-2 text-sm">
        <span className="ml-auto tabular-nums text-muted-foreground">{clamped}%</span>
      </div>
      <Progress
        value={clamped}
        aria-label={schema.label ?? name}
        aria-valuemin={0}
        aria-valuemax={100}
        aria-valuenow={clamped}
        aria-valuetext={`${clamped}%`}
      />
    </div>
  );
}

/** One-time-code input; slot count from `props.length` (default 6). */
export function OtpWidget({ value, onChange, schema, disabled, readonly, name }: WidgetProps<string>) {
  const wanted = Number(schema.props?.length ?? 6);
  const length = Number.isFinite(wanted) && wanted > 0 ? Math.min(wanted, 12) : 6;
  return (
    <InputOTP
      id={name}
      name={name}
      maxLength={length}
      value={String(value ?? "")}
      onChange={(v) => onChange(v)}
      disabled={disabled || readonly}
      inputMode="numeric"
      autoComplete="one-time-code"
      aria-label={schema.label ?? name}
    >
      <InputOTPGroup>
        {Array.from({ length }, (_, i) => (
          <InputOTPSlot key={i} index={i} />
        ))}
      </InputOTPGroup>
    </InputOTP>
  );
}

/** Segmented control (toggle group) sharing the radio options contract. */
export function SegmentedWidget({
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
    <ToggleGroup
      type="single"
      variant="outline"
      value={value == null ? "" : String(value)}
      onValueChange={(v) => {
        // Radix emits "" when the active segment is toggled off; forward it so
        // the value can return to empty (matching select's empty option).
        onChange(v ?? "");
      }}
      disabled={disabled || readonly}
      aria-label={schema.label ?? name}
    >
      {opts.map((o) => (
        <ToggleGroupItem key={String(o.value)} value={String(o.value)} disabled={o.disabled}>
          {o.label}
        </ToggleGroupItem>
      ))}
    </ToggleGroup>
  );
}
