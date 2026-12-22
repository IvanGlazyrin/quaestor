/** FilterEngine — scope/filter panel rendered from schema; emits filter changes. */
import { useEffect, useId, useRef, useState } from "react";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Checkbox } from "@/components/ui/checkbox";
import { Switch } from "@/components/ui/switch";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { normalizeRawOptions, type RawOptions } from "@/lib/options";
import { getterFrom, matchesConditions } from "@/lib/conditional";
import { useT } from "@/lib/i18n";
import { parseDateRange } from "@/widgets/date-widgets";
import type { FilterSchema, SelectOption } from "@quaestor/spec";
import { humanize } from "@/lib/format";

/** Typed text/number filters settle before navigating; selects and dates apply at once. */
const DEBOUNCE_MS = 300;

/** Radix forbids an empty SelectItem value; the "all" entry renders under this sentinel. */
const ALL_SELECT_VALUE = "__all__";

export interface FilterEngineProps {
  filters: FilterSchema[];
  value: Record<string, unknown>;
  onChange: (next: Record<string, unknown>) => void;
  /** Options for relation filters keyed by filter name. */
  relationOptions?: Record<string, SelectOption[]>;
}

export function FilterEngine({ filters, value, onChange, relationOptions }: FilterEngineProps) {
  const t = useT();
  // Unique per engine instance: labels and controls stay paired without
  // colliding across nested groups or several filter panels on one page (F06).
  const baseId = useId();
  // Draft values for debounced inputs, keyed by filter name (also drives the pending hint).
  const [drafts, setDrafts] = useState<Record<string, string>>({});
  const draftsRef = useRef<Record<string, string>>({});
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  // Latest value seen from props, plus optimistic local updates, so a flush
  // after 300ms does not merge into a stale snapshot.
  const valueRef = useRef(value);
  useEffect(() => {
    valueRef.current = value;
  }, [value]);
  useEffect(
    () => () => {
      if (timer.current) clearTimeout(timer.current);
    },
    [],
  );
  if (!filters.length) return null;

  function clearDrafts() {
    if (timer.current) {
      clearTimeout(timer.current);
      timer.current = null;
    }
    draftsRef.current = {};
    setDrafts({});
  }

  /** Apply every pending draft in one change (timer, Enter, blur, or a sibling filter change). */
  function flushDrafts(): Record<string, unknown> | null {
    const pending = draftsRef.current;
    if (!Object.keys(pending).length) return null;
    clearDrafts();
    const next = { ...valueRef.current };
    for (const [name, raw] of Object.entries(pending)) {
      if (raw === "") delete next[name];
      else next[name] = raw;
    }
    valueRef.current = next;
    return next;
  }

  function set(name: string, v: unknown) {
    // Absorb pending drafts so a select change never drops freshly typed text.
    const next = flushDrafts() ?? { ...valueRef.current };
    if (v == null || v === "" || v === false) delete next[name];
    else next[name] = v;
    valueRef.current = next;
    onChange(next);
  }

  function setDraft(name: string, raw: string) {
    draftsRef.current = { ...draftsRef.current, [name]: raw };
    setDrafts(draftsRef.current);
    if (timer.current) clearTimeout(timer.current);
    timer.current = setTimeout(() => {
      timer.current = null;
      const next = flushDrafts();
      if (next) onChange(next);
    }, DEBOUNCE_MS);
  }

  function flushNow() {
    const next = flushDrafts();
    if (next) onChange(next);
  }

  return (
    <div className="flex flex-wrap items-end gap-3 rounded-lg border bg-muted/30 p-3">
      {filters.map((f, i) => {
        // Conditions gate the control against the current filter values. SQL
        // fragments stay opaque (see matchesConditions), so nothing hides on them.
        if (!matchesConditions(f.conditions, getterFrom(value), value[f.name])) return null;
        const label = f.label ?? humanize(f.name);
        const cur = value[f.name];
        const controlId = `${baseId}-${f.name}`;
        if (f.type === "group") {
          const groupLabelId = `${controlId}-group-${i}`;
          return (
            <div
              key={`${f.name ?? "group"}:${label}:${i}`}
              role="group"
              aria-labelledby={groupLabelId}
              className="w-full rounded-md border bg-background/60 p-3"
            >
              <Label id={groupLabelId} className="mb-2 block text-xs font-medium">
                {label}
              </Label>
              <FilterEngine
                filters={f.filters ?? []}
                value={value}
                onChange={onChange}
                relationOptions={relationOptions}
              />
            </div>
          );
        }
        const debounced = f.type === "text" || f.type === "number";
        return (
          <div key={f.name} className="flex flex-col gap-1">
            <Label htmlFor={f.type === "daterange" ? `${controlId}-from` : controlId} className="text-xs">
              {label}
            </Label>
            {f.type === "checkbox" || f.type === "switch" ? (
              <div className="flex h-9 items-center">
                {f.type === "switch" ? (
                  <Switch
                    id={controlId}
                    aria-label={label}
                    checked={cur === true || cur === "1"}
                    onCheckedChange={(c) => set(f.name, c)}
                  />
                ) : (
                  <Checkbox
                    id={controlId}
                    aria-label={label}
                    checked={cur === true || cur === "1"}
                    onCheckedChange={(c) => set(f.name, c === true)}
                  />
                )}
              </div>
            ) : f.type === "relation" ? (
              <Select
                value={cur == null ? "" : String(cur)}
                onValueChange={(v) => set(f.name, v === ALL_SELECT_VALUE ? undefined : v)}
              >
                <SelectTrigger id={controlId} aria-label={label} className="w-44">
                  <SelectValue placeholder={f.emptyOption ?? t("filter.all")} />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value={ALL_SELECT_VALUE}>{f.emptyOption ?? t("filter.all")}</SelectItem>
                  {(relationOptions?.[f.name] ?? []).map((o) => (
                    <SelectItem key={String(o.value)} value={String(o.value)}>
                      {o.label}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            ) : f.type === "select" ? (
              <Select
                value={cur == null ? "" : String(cur)}
                onValueChange={(v) => set(f.name, v === ALL_SELECT_VALUE ? undefined : v)}
              >
                <SelectTrigger id={controlId} aria-label={label} className="w-44">
                  <SelectValue placeholder={f.emptyOption ?? t("filter.all")} />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value={ALL_SELECT_VALUE}>{f.emptyOption ?? t("filter.all")}</SelectItem>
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
                  id={`${controlId}-from`}
                  className="w-36"
                  type="date"
                  aria-label={`${label}: ${t("filter.from")}`}
                  value={parseDateRange(cur).from}
                  onChange={(e) => setRange(f.name, e.target.value, parseDateRange(cur).to)}
                />
                <span className="text-muted-foreground">—</span>
                <Input
                  id={`${controlId}-to`}
                  className="w-36"
                  type="date"
                  aria-label={`${label}: ${t("filter.to")}`}
                  value={parseDateRange(cur).to}
                  onChange={(e) => setRange(f.name, parseDateRange(cur).from, e.target.value)}
                />
              </div>
            ) : (
              <Input
                id={controlId}
                className="w-44"
                aria-label={label}
                type={f.type === "date" ? "date" : f.type === "number" ? "number" : "text"}
                value={
                  debounced ? (drafts[f.name] ?? (cur == null ? "" : String(cur))) : cur == null ? "" : String(cur)
                }
                onChange={(e) =>
                  debounced ? setDraft(f.name, e.target.value) : set(f.name, e.target.value || undefined)
                }
                onBlur={debounced ? flushNow : undefined}
                onKeyDown={
                  debounced
                    ? (e) => {
                        if (e.key === "Enter") flushNow();
                      }
                    : undefined
                }
              />
            )}
          </div>
        );
      })}
      {Object.keys(drafts).length > 0 && (
        <span role="status" aria-live="polite" className="text-xs text-muted-foreground">
          {t("filter.applying")}
        </span>
      )}
    </div>
  );

  function setRange(name: string, from: string, to: string) {
    if (!from && !to) set(name, undefined);
    else set(name, { from, to });
  }
}
