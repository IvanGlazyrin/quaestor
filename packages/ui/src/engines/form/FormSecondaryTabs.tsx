/** FormSecondaryTabs — right-sidebar tabs (SOLID: presentational). */
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { FormFieldsGrid, type FieldRenderProps } from "./FormFieldsGrid";
import { firstKey } from "./form-schema";
import type { FormFields } from "@quaestor/spec";

export function FormSecondaryTabs({
  tabs, fieldProps,
}: { tabs: Record<string, FormFields>; fieldProps: (name: string) => FieldRenderProps }) {
  return (
    <Tabs defaultValue={firstKey(tabs as Record<string, unknown>)}>
      <TabsList>
        {Object.keys(tabs).map((t) => (
          <TabsTrigger key={t} value={t}>{t}</TabsTrigger>
        ))}
      </TabsList>
      {Object.entries(tabs).map(([title, fields]) => (
        <TabsContent key={title} value={title} className="mt-4">
          <Card>
            <CardHeader className="py-3"><CardTitle className="text-sm">{title}</CardTitle></CardHeader>
            <CardContent className="space-y-4">
              <FormFieldsGrid fields={fields} fieldProps={fieldProps} className="space-y-4" />
            </CardContent>
          </Card>
        </TabsContent>
      ))}
    </Tabs>
  );
}
