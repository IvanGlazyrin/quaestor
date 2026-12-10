/** FilterEngine — scope/filter panel rendered from schema; emits filter changes. */
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Checkbox } from "@/components/ui/checkbox";
import { Switch } from "@/components/ui/switch";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { normalizeRawOptions, type RawOptions } from "@/lib/options";
import { useT } from "@/lib/i18n";
import type { FilterSchema, SelectOption } from "@quaestor/spec";
import { humanize } from "@/lib/format";

export interface FilterEngineProps {
  filters: FilterSchema[];
  value: Record<string, unknown>;
  onChange: (next: Record<string, unknown>) => void;
  /** Options for relation filters keyed by filter name. */
  relationOptions?: Record<string, SelectOption[]>;
}

export function FilterEngine({ filters, value, onChange, relationOptions }: FilterEngineProps) {
  const t = useT();
  if (!filters.length) return null;

  function set(name: string, v: unknown) {
    const next = { ...value };
    if (v == null || v === "" || v === false) delete next[name];
    else next[name] = v;
    onChange(next);
  }

  return (
    <div className="flex flex-wrap items-end gap-3 rounded-lg border bg-muted/30 p-3">
      {filters.map((f, i) => {
        const label = f.label ?? humanize(f.name);
        const cur = value[f.name];
        if (f.type === "group") {
          return (
            <div key={`${f.name ?? "group"}:${label}:${i}`} className="w-full rounded-md border bg-background/60 p-3">
              <Label className="mb-2 block text-xs font-medium">{label}</Label>
              <FilterEngine filters={f.filters ?? []} value={value} onChange={onChange} relationOptions={relationOptions} />
            </div>
          );
        }
        return (
          <div key={f.name} className="flex flex-col gap-1">
            <Label className="text-xs">{label}</Label>
            {f.type === "checkbox" || f.type === "switch" ? (
              <div className="flex h-9 items-center">
                {f.type === "switch" ? (
                  <Switch checked={cur === true || cur === "1"} onCheckedChange={(c) => set(f.name, c)} />
                ) : (
                  <Checkbox checked={cur === true || cur === "1"} onCheckedChange={(c) => set(f.name, c === true)} />
                )}
              </div>
            ) : f.type === "relation" ? (
              <Select value={cur == null ? "" : String(cur)} onValueChange={(v) => set(f.name, v || undefined)}>
                <SelectTrigger className="w-44">
                  <SelectValue placeholder={f.emptyOption ?? t("filter.all")} />
                </SelectTrigger>
                <SelectContent>
                  {(relationOptions?.[f.name] ?? []).map((o) => (
                    <SelectItem key={String(o.value)} value={String(o.value)}>
                      {o.label}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            ) : f.type === "select" ? (
              <Select value={cur == null ? "" : String(cur)} onValueChange={(v) => set(f.name, v || undefined)}>
                <SelectTrigger className="w-44">
                  <SelectValue placeholder={f.emptyOption ?? t("filter.all")} />
                </SelectTrigger>
                <SelectContent>
                  {normalizeRawOptions((f.options ?? []) as RawOptions).map((opt) => (
                    <SelectItem key={String(opt.value)} value={String(opt.value)}>
                      {opt.label}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            ) : f.type === "daterange" ? (
              <div className="flex items-center gap-1">
                <Input
                  className="w-36"
                  type="date"
                  aria-label={`${label}: ${t("filter.from")}`}
                  value={parseRange(cur).from}
                  onChange={(e) => setRange(f.name, e.target.value, parseRange(cur).to)}
                />
                <span className="text-muted-foreground">—</span>
                <Input
                  className="w-36"
                  type="date"
                  aria-label={`${label}: ${t("filter.to")}`}
                  value={parseRange(cur).to}
                  onChange={(e) => setRange(f.name, parseRange(cur).from, e.target.value)}
                />
              </div>
            ) : (
              <Input
                className="w-44"
                type={f.type === "date" ? "date" : f.type === "number" ? "number" : "text"}
                value={cur == null ? "" : String(cur)}
                onChange={(e) => set(f.name, e.target.value || undefined)}
              />
            )}
          </div>
        );
      })}
    </div>
  );

  function setRange(name: string, from: string, to: string) {
    if (!from && !to) set(name, undefined);
    else set(name, { from, to });
  }
}

function parseRange(value: unknown): { from: string; to: string } {
  if (value && typeof value === "object" && !Array.isArray(value)) {
    const raw = value as { from?: unknown; to?: unknown };
    return { from: raw.from == null ? "" : String(raw.from), to: raw.to == null ? "" : String(raw.to) };
  }
  if (typeof value === "string") {
    const [from, to] = value.split("|");
    return { from: from ?? "", to: to ?? "" };
  }
  return { from: "", to: "" };
}
