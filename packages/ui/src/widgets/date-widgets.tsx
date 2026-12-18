/** Date / datetime / time widgets (shadcn Calendar + Input). */
import { useState } from "react";
import { CalendarIcon, X } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Calendar } from "@/components/ui/calendar";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import { Input } from "@/components/ui/input";
import { cn } from "@/lib/utils";
import { useT } from "@/lib/i18n";
import type { WidgetProps } from "./widget-registry";

function toDate(value: unknown): Date | undefined {
  if (!value) return undefined;
  if (value instanceof Date) return value;
  const d = new Date(String(value));
  return Number.isNaN(d.getTime()) ? undefined : d;
}

export function DateWidget({ value, onChange, onBlur, disabled, readonly, name, schema }: WidgetProps<string>) {
  const [open, setOpen] = useState(false);
  const date = toDate(value);
  const t = useT();
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <Button
          type="button"
          variant="outline"
          name={name}
          disabled={disabled || readonly}
          className={cn("w-full justify-start font-normal", !date && "text-muted-foreground")}
          onBlur={onBlur}
        >
          <CalendarIcon className="mr-2 size-4" />
          {date ? date.toLocaleDateString() : (schema.placeholder ?? t("common.chooseDate"))}
        </Button>
      </PopoverTrigger>
      <PopoverContent className="w-auto p-0" align="start">
        <Calendar
          mode="single"
          selected={date}
          onSelect={(d) => {
            onChange(d ? toIsoDate(d) : "");
            setOpen(false);
          }}
        />
      </PopoverContent>
    </Popover>
  );
}

function toIsoDate(d: Date): string {
  const y = d.getFullYear();
  const m = String(d.getMonth() + 1).padStart(2, "0");
  const day = String(d.getDate()).padStart(2, "0");
  return `${y}-${m}-${day}`;
}

export function DateTimeWidget({ value, onChange, onBlur, disabled, readonly, name, schema }: WidgetProps<string>) {
  return (
    <Input
      name={name}
      type="datetime-local"
      value={toLocalDateTimeInput(value)}
      placeholder={schema.placeholder}
      disabled={disabled}
      readOnly={readonly}
      onChange={(e) => onChange(e.target.value)}
      onBlur={onBlur}
    />
  );
}

function toLocalDateTimeInput(value: unknown): string {
  if (value == null || value === "") return "";
  if (typeof value === "string") {
    // Already a local wall-clock value (no zone designator): keep it as-is.
    if (/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}(?::\d{2}(?:\.\d+)?)?$/.test(value)) return value.slice(0, 16);
    // A bare date means local midnight, not UTC midnight.
    if (/^\d{4}-\d{2}-\d{2}$/.test(value)) return `${value}T00:00`;
  }
  // Anything with Z/offset is an instant: convert through local getters
  // instead of slicing, which would display UTC wall time as if it were local.
  const d = value instanceof Date ? value : typeof value === "number" ? new Date(value) : new Date(String(value));
  if (Number.isNaN(d.getTime())) return "";
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

export function TimeWidget({ value, onChange, onBlur, disabled, readonly, name, schema }: WidgetProps<string>) {
  return (
    <Input
      name={name}
      type="time"
      value={value ?? ""}
      placeholder={schema.placeholder}
      disabled={disabled}
      readOnly={readonly}
      onChange={(e) => onChange(e.target.value)}
      onBlur={onBlur}
    />
  );
}

export interface DateRangeValue {
  from: string;
  to: string;
}

/** Accept the shapes the backend/October may send: "from|to", {from,to}, [from,to]. */
export function parseDateRange(value: unknown): DateRangeValue {
  if (value && typeof value === "object" && !Array.isArray(value)) {
    const v = value as Record<string, unknown>;
    return { from: v.from == null ? "" : String(v.from), to: v.to == null ? "" : String(v.to) };
  }
  if (Array.isArray(value)) {
    return { from: value[0] == null ? "" : String(value[0]), to: value[1] == null ? "" : String(value[1]) };
  }
  if (typeof value === "string" && value !== "") {
    const [from = "", to = ""] = value.split("|");
    return { from, to };
  }
  return { from: "", to: "" };
}

export function formatDateRange({ from, to }: DateRangeValue): string {
  if (from && to) return `${from} – ${to}`;
  return from || to || "";
}

/**
 * Date range picker. The value round-trips as "from|to" (the same scalar
 * string format list filters serialize), so it stays safe for SQL columns;
 * object and array shapes are accepted on input. Only complete ranges are
 * emitted: an in-progress pick or a cleared range collapses to "".
 */
export function DateRangeWidget({ value, onChange, disabled, readonly, name, schema }: WidgetProps) {
  const [open, setOpen] = useState(false);
  // In-progress pick: kept locally so the calendar stays controlled while the
  // form value remains "" until both ends are chosen.
  const [pending, setPending] = useState<{ from: Date; to?: Date } | undefined>(undefined);
  const t = useT();
  const range = parseDateRange(value);
  const display = formatDateRange(range);
  const selected =
    pending ?? (range.from ? { from: toDate(range.from), to: range.to ? toDate(range.to) : undefined } : undefined);
  return (
    <Popover
      open={open}
      onOpenChange={(next) => {
        setOpen(next);
        if (!next) setPending(undefined);
      }}
    >
      <PopoverTrigger asChild>
        <Button
          type="button"
          variant="outline"
          name={name}
          disabled={disabled || readonly}
          className={cn("w-full justify-start font-normal", !display && "text-muted-foreground")}
        >
          <CalendarIcon className="mr-2 size-4" />
          {display || schema.placeholder || t("common.chooseDate")}
        </Button>
      </PopoverTrigger>
      <PopoverContent className="w-auto p-0" align="start">
        <Calendar
          mode="range"
          min={1}
          resetOnSelect
          selected={selected}
          onSelect={(r) => {
            if (!r?.from || !r.to) {
              setPending(r?.from ? { from: r.from } : undefined);
              onChange("");
              return;
            }
            setPending(undefined);
            onChange(`${toIsoDate(r.from)}|${toIsoDate(r.to)}`);
            setOpen(false);
          }}
        />
        <div className="flex justify-end border-t p-1">
          <Button
            type="button"
            variant="ghost"
            size="sm"
            disabled={disabled || readonly}
            onClick={() => {
              onChange("");
              setOpen(false);
            }}
          >
            <X className="mr-1 size-4" />
            {t("common.remove")}
          </Button>
        </div>
      </PopoverContent>
    </Popover>
  );
}
