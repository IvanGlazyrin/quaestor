/**
 * @quaestor/ui — framework-agnostic React + TS + shadcn/ui + Inertia UI core.
 * Public API. Depends ONLY on @quaestor/spec.
 *
 * This is the library entry (`dist/lib/index.js`). The standalone embed
 * bundle used by backend adapters is built separately from `src/app.tsx`.
 * Styles are not imported here: consumers import `@quaestor/ui/styles.css`.
 */

/* Pages */
export { default as ResourceIndex } from "./pages/ResourceIndex";
export type { ResourceIndexProps } from "./pages/ResourceIndex";
export { default as ResourceForm } from "./pages/ResourceForm";
export type { ResourceFormProps } from "./pages/ResourceForm";
export { default as Builder } from "./pages/Builder";

/* UI primitives (for custom widgets / host components) */
export { Button, buttonVariants } from "./components/ui/button";
export { Input } from "./components/ui/input";
export {
  Field,
  FieldLabel,
  FieldDescription,
  FieldError,
  FieldGroup,
  FieldLegend,
  FieldSeparator,
  FieldSet,
  FieldContent,
  FieldTitle,
} from "./components/ui/field";
export { cn } from "./lib/utils";

/* Engines */
export { ListEngine } from "./engines/list/ListEngine";
export type { ListEngineProps } from "./engines/list/ListEngine";
export { FilterEngine } from "./engines/list/FilterEngine";
export {
  columnRendererRegistry,
  registerColumnRenderer,
  ColumnRendererRegistry,
} from "./engines/list/column-renderer-registry";
export type { ColumnRenderer } from "./engines/list/column-renderer-registry";
export type { FilterEngineProps } from "./engines/list/FilterEngine";
export { FormEngine, flattenFields } from "./engines/form/FormEngine";
export type { FormEngineProps } from "./engines/form/FormEngine";
export { FieldRenderer } from "./engines/form/field-renderer";
export type { FieldRendererProps } from "./engines/form/field-renderer";
export { RelationManager, RelationDrawer } from "./engines/relation/RelationManager";
export type { RelationManagerProps } from "./engines/relation/RelationManager";

/* Widgets */
export { widgetRegistry, registerWidget, WidgetRegistry } from "./widgets/widget-registry";
export type { WidgetProps, WidgetComponent } from "./widgets/widget-registry";
export { registerBuiltinWidgets } from "./widgets/register-builtins";

/* i18n */
export { I18nProvider, useT, useLocale, translate, localeDictionary, ru, en } from "./lib/i18n";
export type { TranslationKey, TranslationParams, TranslationOverrides, TFunction } from "./lib/i18n";

/* Runtime customization (window.Quaestor) */
export { installQuaestorRuntime, createRuntimeApi } from "./runtime";
export type { QuaestorRuntimeApi } from "./runtime";

/* Layout */
export { AppLayout } from "./layout/AppLayout";
export type { AppLayoutProps } from "./layout/AppLayout";
export { ThemeProvider, useTheme } from "./layout/theme";
export type { Theme } from "./layout/theme";

/* Pure helpers */
export { validateValue, parseRules, isRequired, hasRule } from "./lib/rules";
export { isFieldVisible, isFieldEnabled, evalCondition, getterFrom } from "./lib/conditional";
export { humanize, getPath, formatCellValue, truthy } from "./lib/format";
export { buildListParams, toggleSort, withParams } from "./engines/list/list-query";
export { normalizeOptions, schemaOptions, toSelectOption } from "./lib/options";

/* Re-export the contract (single source of truth) */
export type * from "@quaestor/spec";
/* `export type *` drops runtime values; re-export spec helpers explicitly. */
export { emptyListQuery } from "@quaestor/spec";
