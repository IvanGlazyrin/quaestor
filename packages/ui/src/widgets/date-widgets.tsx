/** Date / datetime / time widgets (shadcn Calendar + Input). */
import { useState } from "react";
import { CalendarIcon } from "lucide-react";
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
          {date ? date.toLocaleDateString() : schema.placeholder ?? t("common.chooseDate")}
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
  if (!value) return "";
  if (typeof value === "string" && /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}/.test(value)) return value.slice(0, 16);
  const d = new Date(String(value));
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
