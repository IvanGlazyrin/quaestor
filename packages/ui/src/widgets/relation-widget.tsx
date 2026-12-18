/** Relation widget: searchable select for belongsTo / hasOne; multi for belongsToMany. */
import { useEffect, useState } from "react";
import { Check, ChevronsUpDown, X } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { HoverCard, HoverCardContent, HoverCardTrigger } from "@/components/ui/hover-card";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import { Command, CommandEmpty, CommandGroup, CommandInput, CommandItem, CommandList } from "@/components/ui/command";
import { cn } from "@/lib/utils";
import { useT } from "@/lib/i18n";
import type { SelectOption } from "@quaestor/spec";
import type { WidgetProps } from "./widget-registry";

export function RelationWidget(props: WidgetProps) {
  const { schema, value, onChange, disabled, readonly, name, options, onRelationSearch, renderRelationManager } = props;
  const multiple = Boolean(schema.multiple);
  const [open, setOpen] = useState(false);
  const [search, setSearch] = useState("");
  const [asyncOptions, setAsyncOptions] = useState<SelectOption[]>([]);
  const t = useT();

  const baseOptions = options ?? [];
  const combined = dedupe([...baseOptions, ...asyncOptions]);

  useEffect(() => {
    if (!onRelationSearch || !search) {
      setAsyncOptions([]);
      return;
    }
    let cancelled = false;
    const t = setTimeout(() => {
      onRelationSearch(search).then((opts) => {
        if (!cancelled) setAsyncOptions(opts);
      });
    }, 200);
    return () => {
      cancelled = true;
      clearTimeout(t);
    };
  }, [search, onRelationSearch]);

  const selectedValues = multiple
    ? (Array.isArray(value) ? value : value == null || value === "" ? [] : [value]).map((v) => String(v))
    : value == null || value === ""
      ? []
      : [String(value)];

  const filtered = combined.filter((o) => o.label.toLowerCase().includes(search.toLowerCase()));

  function toggle(optValue: string) {
    if (multiple) {
      const next = selectedValues.includes(optValue)
        ? selectedValues.filter((v) => v !== optValue)
        : [...selectedValues, optValue];
      onChange(next);
    } else {
      onChange(optValue);
      setOpen(false);
    }
  }

  const labelOf = (v: string) => combined.find((o) => String(o.value) === v)?.label ?? v;
  const clearable = !multiple && selectedValues.length > 0 && !disabled && !readonly;

  return (
    <div className="space-y-2" data-name={name}>
      <div className="flex items-center gap-1">
        <Popover open={open} onOpenChange={setOpen}>
          <PopoverTrigger asChild>
            <Button
              type="button"
              variant="outline"
              role="combobox"
              aria-expanded={open}
              disabled={disabled || readonly}
              className="w-full flex-1 justify-between font-normal"
            >
              {multiple ? (
                <span className="truncate">
                  {selectedValues.length
                    ? t("common.selectedCount", { count: selectedValues.length })
                    : (schema.placeholder ?? t("common.choose"))}
                </span>
              ) : (
                <span className="truncate">
                  {selectedValues.length ? labelOf(selectedValues[0]) : (schema.placeholder ?? t("common.choose"))}
                </span>
              )}
              <ChevronsUpDown className="ml-2 size-4 shrink-0 opacity-50" />
            </Button>
          </PopoverTrigger>
          <PopoverContent className="w-[--radix-popover-trigger-width] p-0" align="start">
            <Command shouldFilter={false}>
              <CommandInput placeholder={t("common.searchPlaceholder")} value={search} onValueChange={setSearch} />
              <CommandList>
                <CommandEmpty>{t("common.notFound")}</CommandEmpty>
                <CommandGroup>
                  {filtered.map((o) => (
                    <CommandItem key={String(o.value)} value={String(o.value)} onSelect={() => toggle(String(o.value))}>
                      <Check
                        className={cn(
                          "mr-2 size-4",
                          selectedValues.includes(String(o.value)) ? "opacity-100" : "opacity-0",
                        )}
                      />
                      {o.label}
                    </CommandItem>
                  ))}
                </CommandGroup>
              </CommandList>
            </Command>
          </PopoverContent>
        </Popover>
        {clearable && (
          <Button
            type="button"
            variant="ghost"
            size="icon"
            aria-label={t("common.remove")}
            onClick={() => onChange("")}
          >
            <X className="size-4" />
          </Button>
        )}
      </div>

      {multiple && selectedValues.length > 0 && (
        <div className="flex flex-wrap gap-1">
          {selectedValues.map((v) => (
            <Badge key={v} variant="secondary" className="gap-1">
              <HoverCard openDelay={200} closeDelay={50}>
                <HoverCardTrigger asChild>
                  <span
                    tabIndex={0}
                    className="cursor-default rounded-sm outline-none focus-visible:ring-2 focus-visible:ring-ring/50"
                  >
                    {labelOf(v)}
                  </span>
                </HoverCardTrigger>
                <HoverCardContent align="start" className="w-56 p-2.5">
                  <p className="font-medium">{labelOf(v)}</p>
                  <p className="break-all text-xs text-muted-foreground">{v}</p>
                </HoverCardContent>
              </HoverCard>
              {!disabled && !readonly && (
                <button type="button" onClick={() => toggle(v)} aria-label={t("common.remove")}>
                  <X className="size-3" />
                </button>
              )}
            </Badge>
          ))}
        </div>
      )}

      {renderRelationManager?.()}
    </div>
  );
}

function dedupe(opts: SelectOption[]): SelectOption[] {
  const seen = new Set<string>();
  const out: SelectOption[] = [];
  for (const o of opts) {
    const k = String(o.value);
    if (seen.has(k)) continue;
    seen.add(k);
    out.push(o);
  }
  return out;
}
