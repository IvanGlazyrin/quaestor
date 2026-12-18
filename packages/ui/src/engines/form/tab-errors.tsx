/** Shared tab error feedback for FormTabs / FormSecondaryTabs. */
import { useEffect, useRef, useState } from "react";
import { firstKey } from "./form-schema";
import type { FieldRenderProps } from "./FormFieldsGrid";
import type { FormFields } from "@quaestor/spec";

export interface TabErrorState {
  /** Selected tab, falling back to the first tab when the selection is stale. */
  current: string;
  setActive: (value: string) => void;
  /** Number of fields with an error, per tab. */
  errorCounts: Record<string, number>;
}

/**
 * Radix unmounts inactive tab content, so an error in another tab is invisible
 * and the submit looks like it did nothing. Count errors per tab (validation and
 * server errors both live in RHF) and jump to the first tab that has one, on a
 * new error or a new submit attempt.
 */
export function useTabErrorState(
  tabs: Record<string, FormFields>,
  fieldProps: (name: string) => FieldRenderProps,
  submitCount = 0,
): TabErrorState {
  const entries = Object.entries(tabs);
  const tabNames = entries.map(([title]) => title);
  const [active, setActive] = useState(() => firstKey(tabs as Record<string, unknown>));

  // Only errors addressed to a field of this tab count: a general server error
  // (e.g. `message`) belongs to no tab and is shown in the form summary instead,
  // so it must not switch tabs.
  const errorCounts = Object.fromEntries(
    entries.map(([title, fields]) => [
      title,
      Object.keys(fields).filter((name) => Boolean(fieldProps(name).rhfError)).length,
    ]),
  );
  const errorTab = tabNames.find((title) => errorCounts[title] > 0);

  const lastErrorTab = useRef<string | undefined>(undefined);
  const lastSubmitCount = useRef(submitCount);
  useEffect(() => {
    const errorTabChanged = errorTab !== lastErrorTab.current;
    const submitted = submitCount !== lastSubmitCount.current;
    lastErrorTab.current = errorTab;
    lastSubmitCount.current = submitCount;
    if (errorTab && (errorTabChanged || submitted)) setActive(errorTab);
  }, [errorTab, submitCount]);

  return {
    current: tabNames.includes(active) ? active : (tabNames[0] ?? ""),
    setActive,
    errorCounts,
  };
}

/** Count bubble rendered inside a tab trigger. */
export function TabErrorBadge({ count }: { count: number }) {
  if (count <= 0) return null;
  return (
    <span className="ml-1 inline-flex min-w-5 items-center justify-center rounded-full bg-destructive px-1.5 text-xs font-medium text-white tabular-nums">
      {count}
    </span>
  );
}
