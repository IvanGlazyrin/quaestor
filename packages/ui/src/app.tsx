/**
 * Embedded app entry (built as standalone `quaestor-ui.js` for backends).
 * Boots an Inertia app reading `data-page`, resolving Quaestor pages.
 */
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { createInertiaApp } from "@inertiajs/react";
import { registerBuiltinWidgets } from "./widgets/register-builtins";
import { installQuaestorRuntime } from "./runtime";
import ResourceIndex from "./pages/ResourceIndex";
import ResourceForm from "./pages/ResourceForm";
import Builder from "./pages/Builder";
import type { ComponentType } from "react";
import "./styles/globals.css";

registerBuiltinWidgets();
installQuaestorRuntime();

// Inertia page components keyed by component name returned by the backend.
const pages: Record<string, ComponentType<any>> = {
  ResourceIndex,
  ResourceForm,
  Builder,
};

createInertiaApp({
  id: "app",
  resolve: (name: string) => {
    const page = pages[name];
    if (!page) {
      // eslint-disable-next-line no-console
      console.error(`[quaestor] unknown Inertia page: ${name}`);
      return pages.ResourceIndex;
    }
    return page;
  },
  setup({ el, App, props }) {
    createRoot(el).render(
      <StrictMode>
        <App {...props} />
      </StrictMode>,
    );
  },
  progress: { color: "#4f46e5" },
});
