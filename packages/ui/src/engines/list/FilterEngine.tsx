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
  if (!filters.length) return null;

  function set(name: string, v: unknown) {
    const next = { ...value };
    if (v == null || v === "" || v === false) delete next[name];
    else next[name] = v;
    onChange(next);
  }

  return (
    <div className="flex flex-wrap items-end gap-3 rounded-lg border bg-muted/30 p-3">
      {filters.map((f) => {
        const label = f.label ?? humanize(f.name);
        const cur = value[f.name];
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
                  <SelectValue placeholder="Все" />
                </SelectTrigger>
                <SelectContent>
                  {(relationOptions?.[f.name] ?? relationOptionsFromFilter(f)).map((o) => (
                    <SelectItem key={String(o.value)} value={String(o.value)}>
                      {o.label}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            ) : f.type === "select" ? (
              <Select value={cur == null ? "" : String(cur)} onValueChange={(v) => set(f.name, v || undefined)}>
                <SelectTrigger className="w-44">
                  <SelectValue placeholder="Все" />
                </SelectTrigger>
                <SelectContent>
                  {(f.options ?? []).map((o) => {
                    const opt = typeof o === "string" || typeof o === "number" ? { value: o, label: String(o) } : o;
                    return (
                      <SelectItem key={String(opt.value)} value={String(opt.value)}>
                        {opt.label}
                      </SelectItem>
                    );
                  })}
                </SelectContent>
              </Select>
            ) : (
              <Input
                className="w-44"
                type={f.type === "date" ? "date" : "text"}
                value={cur == null ? "" : String(cur)}
                onChange={(e) => set(f.name, e.target.value || undefined)}
              />
            )}
          </div>
        );
      })}
    </div>
  );
}

function relationOptionsFromFilter(_f: FilterSchema): SelectOption[] {
  return [];
}
