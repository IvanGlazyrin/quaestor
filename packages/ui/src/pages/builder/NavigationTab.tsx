/** Builder → Navigation & Permissions tab: menu placement and permission keys. */
import { useState } from "react";
import { toast } from "sonner";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { jsonMutationHeaders } from "@/lib/http";
import type { PermissionKey, ResourceSchema } from "@quaestor/spec";

export interface NavigationTabProps {
  api: string;
  res: ResourceSchema;
  setRes: (next: ResourceSchema) => void;
  initialKeys: PermissionKey[];
  navigation: { label: string; items: unknown[] }[];
  onSave: () => Promise<void>;
  saving: boolean;
}

export function NavigationTab({ api, res, setRes, initialKeys, navigation, onSave, saving }: NavigationTabProps) {
  const [keys, setKeys] = useState<PermissionKey[]>(initialKeys);

  const group = res.navigation?.group ?? "";
  const order = res.navigation?.order ?? 0;
  const view = res.permissions?.view ?? "";
  const manage = res.permissions?.manage ?? "";

  async function generateKeys() {
    const r = await fetch(`${api}/permissions`, {
      method: "POST",
      headers: jsonMutationHeaders(),
      body: JSON.stringify({ resource: res.resource, label: res.label, permissions: { view, manage } }),
    });
    const j = await r.json();
    const generated: PermissionKey[] = j.permissions ?? [];
    setKeys(generated);
    const vKey = generated.find((k) => k.action === "view")?.key ?? view;
    const mKey = generated.find((k) => k.action === "manage")?.key ?? manage;
    setRes({ ...res, permissions: { ...res.permissions, view: vKey, manage: mKey } });
    toast.success("Ключи прав сгенерированы");
  }

  return (
    <div className="space-y-4">
      <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
        <Card>
          <CardHeader>
            <CardTitle>Навигация</CardTitle>
          </CardHeader>
          <CardContent className="space-y-3">
            <div>
              <Label>Группа меню</Label>
              <Input
                value={group}
                onChange={(e) =>
                  setRes({ ...res, navigation: { ...res.navigation, group: e.target.value || undefined } })
                }
                placeholder="Telemetry"
              />
            </div>
            <div>
              <Label>Порядок</Label>
              <Input
                type="number"
                value={order}
                onChange={(e) => setRes({ ...res, navigation: { ...res.navigation, order: Number(e.target.value) } })}
              />
            </div>
            <div className="text-sm text-muted-foreground">
              Существующие группы: {navigation.map((n) => n.label).join(", ") || "—"}
            </div>
          </CardContent>
        </Card>
        <Card>
          <CardHeader className="flex-row items-center justify-between space-y-0">
            <CardTitle>Ключи прав</CardTitle>
            <Button size="sm" onClick={generateKeys}>
              Сгенерировать
            </Button>
          </CardHeader>
          <CardContent className="space-y-3">
            <div>
              <Label>view</Label>
              <Input
                value={view}
                onChange={(e) =>
                  setRes({ ...res, permissions: { ...res.permissions, view: e.target.value || undefined } })
                }
                placeholder="todos.todos.view"
              />
            </div>
            <div>
              <Label>manage</Label>
              <Input
                value={manage}
                onChange={(e) =>
                  setRes({ ...res, permissions: { ...res.permissions, manage: e.target.value || undefined } })
                }
                placeholder="todos.todos.manage"
              />
            </div>
            <div className="flex flex-wrap gap-1">
              {keys.map((k) => (
                <Badge key={k.key} variant="secondary">
                  {k.key}
                </Badge>
              ))}
            </div>
          </CardContent>
        </Card>
      </div>
      <Button onClick={onSave} disabled={saving}>
        {saving ? "Сохранение…" : "Сохранить YAML"}
      </Button>
    </div>
  );
}
