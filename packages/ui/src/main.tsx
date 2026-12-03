/** Dev entry for `vite dev` with mock data (not part of the library build). */
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { registerBuiltinWidgets } from "./widgets/register-builtins";
import { FormEngine } from "./engines/form/FormEngine";
import { AppLayout } from "./layout/AppLayout";
import type { ResourceSchema } from "@quaestor/spec";
import "./styles/globals.css";

registerBuiltinWidgets();

const sensors: ResourceSchema = {
  resource: "sensors",
  table: "sensors",
  label: "Датчики",
  icon: "cpu",
  form: {
    fields: {
      serial: { label: "Серийный номер", type: "text", span: "left", rules: "required|max:64" },
      location: { label: "Местоположение", type: "text", span: "right" },
    },
    tabs: {
      Настройки: {
        calibration: { label: "Калибровка", type: "repeater", form: { key: { type: "text" }, value: { type: "number" } } },
      },
    },
    secondaryTabs: {
      Статус: {
        is_active: { label: "Активен", type: "switch", default: true },
        created_at: { label: "Создан", type: "datetime", readonly: true },
      },
    },
  },
};

function MockApp() {
  return (
    <AppLayout title="Quaestor" navigation={[{ label: "Telemetry", items: [{ resource: "sensors", label: "Датчики", icon: "cpu", url: "/admin/sensors" }] }]}>
      <h1 className="mb-4 text-2xl font-semibold">Mock FormEngine</h1>
      <FormEngine
        resource={sensors}
        mode="create"
        submitUrl="/admin/sensors"
        method="post"
        baseUrl="/admin/sensors"
        onSubmit={() => {}}
      />
    </AppLayout>
  );
}

createRoot(document.getElementById("app")!).render(
  <StrictMode>
    <MockApp />
  </StrictMode>,
);
