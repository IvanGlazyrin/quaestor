/** Dev entry for `vite dev` with mock data (not part of the library build). */
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { registerBuiltinWidgets } from "./widgets/register-builtins";
import { FormEngine } from "./engines/form/FormEngine";
import { AppLayout } from "./layout/AppLayout";
import type { ResourceSchema } from "@quaestor/spec";
import "./styles/globals.css";

registerBuiltinWidgets();

const todos: ResourceSchema = {
  resource: "todos",
  table: "todos",
  label: "Todos",
  icon: "check-square",
  form: {
    fields: {
      title: { label: "Title", type: "text", span: "left", rules: "required|max:255" },
      project_id: { label: "Project", type: "relation", relation: "project", labelField: "name", span: "right" },
    },
    tabs: {
      Details: {
        description: { label: "Description", type: "textarea" },
        tags: { label: "Tags", type: "repeater", form: { name: { type: "text" } } },
      },
    },
    secondaryTabs: {
      Status: {
        is_done: { label: "Done", type: "switch", default: false },
        created_at: { label: "Created at", type: "datetime", readonly: true },
      },
    },
  },
};

function MockApp() {
  return (
    <AppLayout
      title="Quaestor"
      navigation={[
        { label: "Todos", items: [{ resource: "todos", label: "Todos", icon: "check-square", url: "/admin/todos" }] },
      ]}
    >
      <h1 className="mb-4 text-2xl font-semibold">Mock FormEngine</h1>
      <FormEngine
        resource={todos}
        mode="create"
        submitUrl="/admin/todos"
        method="post"
        baseUrl="/admin/todos"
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
