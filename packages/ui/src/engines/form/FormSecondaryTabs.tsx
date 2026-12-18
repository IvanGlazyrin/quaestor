/** FormSecondaryTabs — right-sidebar tabs with per-tab error feedback (SOLID: presentational). */
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { FormFieldsGrid, type FieldRenderProps } from "./FormFieldsGrid";
import { TabErrorBadge, useTabErrorState } from "./tab-errors";
import type { FormFields } from "@quaestor/spec";

export function FormSecondaryTabs({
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
          <Card>
            <CardHeader className="py-3">
              <CardTitle className="text-sm">{title}</CardTitle>
            </CardHeader>
            <CardContent className="space-y-4">
              <FormFieldsGrid fields={fields} fieldProps={fieldProps} className="space-y-4" />
            </CardContent>
          </Card>
        </TabsContent>
      ))}
    </Tabs>
  );
}
