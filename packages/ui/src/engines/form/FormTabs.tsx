/** FormTabs — render named form tabs with per-tab error feedback (SOLID: presentational). */
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { FormFieldsGrid, type FieldRenderProps } from "./FormFieldsGrid";
import { TabErrorBadge, useTabErrorState } from "./tab-errors";
import type { FormFields } from "@quaestor/spec";

export function FormTabs({
  tabs,
  fieldProps,
  submitCount = 0,
}: {
  tabs: Record<string, FormFields>;
  fieldProps: (name: string) => FieldRenderProps;
  /** Increments on every submit attempt; re-focuses the first tab with an error. */
  submitCount?: number;
}) {
  const { current, setActive, errorCounts } = useTabErrorState(tabs, fieldProps, submitCount);

  if (Object.keys(tabs).length === 0) return null;
  return (
    <Tabs value={current} onValueChange={setActive}>
      <TabsList>
        {Object.keys(tabs).map((t) => (
          <TabsTrigger key={t} value={t}>
            {t}
            <TabErrorBadge count={errorCounts[t]} />
          </TabsTrigger>
        ))}
      </TabsList>
      {Object.entries(tabs).map(([title, fields]) => (
        <TabsContent key={title} value={title} className="mt-4">
          <FormFieldsGrid fields={fields} fieldProps={fieldProps} />
        </TabsContent>
      ))}
    </Tabs>
  );
}
