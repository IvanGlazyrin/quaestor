/**
 * Builder (Phase 3) — visual constructor at /admin/builder (dev only).
 * Tabs: Database / Resource / Navigation & Permissions.
 * Talks to dev-only builder API; saves strictly to admin/resources/{name}.yaml.
 *
 * Dev-only tool: intentionally not translated (audit U18) - its strings stay
 * as written instead of going through i18n.
 */
import { useState, useMemo } from "react";
import { toast } from "sonner";
import { AppLayout } from "@/layout/AppLayout";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { jsonMutationHeaders } from "@/lib/http";
import { widgetRegistry } from "@/widgets/widget-registry";
import type { BuilderProps, FieldSchema, ResourceSchema, TableInfo } from "@quaestor/spec";
import { DatabaseTab } from "./builder/DatabaseTab";
import { NavigationTab } from "./builder/NavigationTab";
import { ResourceTab } from "./builder/ResourceTab";
import { resourceFromTable } from "./builder/helpers";

export default function Builder(props: BuilderProps) {
  const { environment } = props;
  // Honor a custom Adapter.BaseURL instead of hardcoding /admin.
  const base = (props.baseUrl ?? "/admin").replace(/\/$/, "");
  const api = `${base}/builder`;
  // Single source of truth: the widget registry (no duplicated type list).
  const widgetTypes = useMemo(() => widgetRegistry.list(), []);
  const [tab, setTab] = useState<"database" | "resource" | "navigation">(props.tab ?? "database");
  const [res, setRes] = useState<ResourceSchema>(
    props.resource ?? { resource: "new_resource", table: "new_table", label: "Новый ресурс" },
  );
  const [saving, setSaving] = useState(false);
  const [savedCrudUrl, setSavedCrudUrl] = useState<string | null>(null);

  async function saveResource() {
    setSaving(true);
    try {
      const r = await fetch(`${api}/resource`, {
        method: "POST",
        headers: jsonMutationHeaders(),
        body: JSON.stringify(res),
      });
      if (!r.ok) throw new Error(await r.text());
      const j = await r.json();
      setSavedCrudUrl(j.crudUrl ?? `/admin/${res.resource}`);
      toast.success("YAML сохранён: " + (j.path ?? ""));
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Ошибка сохранения");
    } finally {
      setSaving(false);
    }
  }

  function handleUseTable(table: TableInfo) {
    setRes(resourceFromTable(table));
    setSavedCrudUrl(null);
    setTab("resource");
    toast.success(`Ресурс заполнен из таблицы ${table.name}`);
  }

  return (
    <AppLayout
      title="Quaestor"
      navigation={props.navigation ?? []}
      permissions={props.permissions}
      currentUrl={props.currentUrl}
      flash={props.flash}
      navigationConfig={props.navigationConfig}
      branding={props.branding}
      breadcrumbs={[{ label: "Builder" }]}
    >
      <div className="mb-4 flex items-center justify-between">
        <h1 className="text-2xl font-semibold">Builder</h1>
        <div className="flex items-center gap-2">
          {savedCrudUrl && (
            <Button size="sm" variant="outline" asChild>
              <a href={savedCrudUrl}>Открыть CRUD</a>
            </Button>
          )}
          <Badge variant="outline">{environment ?? "local"}</Badge>
        </div>
      </div>

      <Tabs value={tab} onValueChange={(v) => setTab(v as typeof tab)}>
        <TabsList>
          <TabsTrigger value="database">Database</TabsTrigger>
          <TabsTrigger value="resource">Resource</TabsTrigger>
          <TabsTrigger value="navigation">Navigation &amp; Permissions</TabsTrigger>
        </TabsList>

        <TabsContent value="database" className="mt-4">
          <DatabaseTab api={api} initialTables={props.tables ?? []} onUseTable={handleUseTable} />
        </TabsContent>
        <TabsContent value="resource" className="mt-4">
          <ResourceTab
            api={api}
            widgetTypes={widgetTypes}
            res={res}
            setRes={setRes}
            onSave={saveResource}
            saving={saving}
            savedCrudUrl={savedCrudUrl}
          />
        </TabsContent>
        <TabsContent value="navigation" className="mt-4">
          <NavigationTab
            api={api}
            res={res}
            setRes={setRes}
            initialKeys={props.permissionKeys ?? []}
            navigation={props.navigation ?? []}
            onSave={saveResource}
            saving={saving}
          />
        </TabsContent>
      </Tabs>
    </AppLayout>
  );
}

export type { FieldSchema };
