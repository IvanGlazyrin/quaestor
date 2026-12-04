/** FormTabs — render named form tabs (SOLID: presentational). */
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { FormFieldsGrid, type FieldRenderProps } from "./FormFieldsGrid";
import { firstKey } from "./form-schema";
import type { FormFields } from "@quaestor/spec";

export function FormTabs({ tabs, fieldProps }: { tabs: Record<string, FormFields>; fieldProps: (name: string) => FieldRenderProps }) {
  if (Object.keys(tabs).length === 0) return null;
  return (
    <Tabs defaultValue={firstKey(tabs as Record<string, unknown>)}>
      <TabsList>
        {Object.keys(tabs).map((t) => (
          <TabsTrigger key={t} value={t}>{t}</TabsTrigger>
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
