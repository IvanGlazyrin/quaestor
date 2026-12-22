/**
 * @quaestor/spec — shared contract layer.
 *
 * Single source of truth for the data exchanged between backend adapters
 * (laravel-go / laravel-php / laravel-rust) and the framework-agnostic
 * React UI core (@quaestor/ui).
 *
 * RULES (see task guardrails):
 *  - The UI core depends ONLY on the types in this file. No Eloquent,
 *    no Go structs, no Rust macros.
 *  - YAML resource schemas (`admin/resources/*.yaml`) are validated against
 *    `resource.schema.json` and parsed into {@link ResourceSchema}.
 *  - YAML is the single source of truth for form/list settings; nothing
 *    about schemas is stored in the database.
 */

/* ------------------------------------------------------------------ */
/* Primitives                                                          */
/* ------------------------------------------------------------------ */

/** Horizontal placement of a form field inside the 12-column grid. */
export type FieldSpan = "left" | "right" | "full" | "adaptive" | "auto";

/** Sort direction. */
export type SortDir = "asc" | "desc";

/** Built-in widget types. Custom widgets may register additional strings. */
export type WidgetType =
  | "text"
  | "textarea"
  | "number"
  | "switch"
  | "checkbox"
  | "radio"
  | "select"
  | "dropdown"
  | "date"
  | "datetime"
  | "time"
  | "email"
  | "password"
  | "hidden"
  | "repeater"
  | "nestedform"
  | "relation"
  | "richtext"
  | "markdown"
  | "codeeditor"
  | "colorpicker"
  | "taglist"
  | "fileupload"
  | "section"
  | "partial"
  | "datepicker"
  | "checkboxlist"
  | "balloon-selector"
  | "hint"
  | "html"
  | "button"
  | "url"
  | "attach"
  | "attachOne"
  | "attachMany"
  | "media"
  | "markup"
  | "daterange"
  | "autocomplete"
  | "slider"
  | "progress"
  | "otp"
  | "segmented"
  | "custom"
  | (string & {});

/** Built-in list column renderers. */
export type ColumnType =
  | "text"
  | "number"
  | "boolean"
  | "switch"
  | "date"
  | "datetime"
  | "relation"
  | "badge"
  | "link"
  | "time"
  | "partial"
  | "image"
  | "currency"
  | "selectable"
  | "timetense"
  | "html"
  | "custom"
  | (string & {});

/** Built-in filter types. */
export type FilterType =
  "checkbox" | "switch" | "select" | "relation" | "text" | "date" | "daterange" | "group" | "number" | (string & {});

/** A single selectable option for `select` / `radio` / relation widgets. */
export interface SelectOption {
  value: string | number;
  label: string;
  /** Optional disabled flag. */
  disabled?: boolean;
}

/** Conditional display / enable logic (October CMS `trigger`). */
export interface TriggerCondition {
  /** What to do when the condition matches. Default: "show". */
  action?: "show" | "hide" | "enable" | "disable";
  /** Sibling field name (dot-notation supported) that drives the condition. */
  field: string;
  /**
   * Condition string. Supported forms:
   *   "checked" | "unchecked" | "empty" | "notEmpty"
   *   "value[foo]" | "value[foo,bar]"   (one of these values)
   *   "regex[/^a/i]"                    (match sibling value against regex)
   */
  condition: string;
}

/* ------------------------------------------------------------------ */
/* Field / form schema                                                 */
/* ------------------------------------------------------------------ */

/** Validation rules. Laravel-style pipe string, e.g. "required|max:64". */
export type ValidationRules = string;

export interface FieldSchema {
  /** Human label. Falls back to a humanized field name. */
  label?: string;
  /** Widget type. Unknown types fall back to a registered custom widget. */
  type: WidgetType;
  /** Grid placement. Default "full". */
  span?: FieldSpan;
  /** Laravel-style validation rules string, e.g. "required|max:64". */
  rules?: ValidationRules;
  /** Default value for create forms. */
  default?: unknown;
  /** Render read-only (value shown, not editable). */
  readonly?: boolean;
  /** Disable the control. */
  disabled?: boolean;
  /** Do not render the field at all. */
  hidden?: boolean;
  /** `section` field: group the following fields into a collapsible block. */
  collapsible?: boolean;
  /** `section` field: start the collapsible block collapsed. */
  collapsed?: boolean;
  placeholder?: string;
  /** Help text under the control. */
  hint?: string;
  /** Comment shown next to the label. */
  comment?: string;

  /* ---- conditional visibility ---- */
  /**
   * Simple form: name of a sibling field; field shows when that field is
   * truthy / non-empty. Mutually compatible with {@link trigger}.
   */
  dependsOn?: string | string[];
  /** October-CMS style trigger condition. */
  trigger?: TriggerCondition;

  /* ---- select / radio ---- */
  options?: Array<SelectOption | string | number> | Record<string, string | number | SelectOption>;
  /** Backend key to resolve options dynamically. */
  optionsSource?: string;

  /* ---- relation ---- */
  /** Relation name on the model. */
  relation?: string;
  /** Backing table / model for the related records. */
  model?: string;
  /**
   * Relation model class emitted by adapters (the Go adapter's `modelClass`
   * key; the TS normalizer folds it into `model`).
   */
  modelClass?: string;
  /** Attribute shown as the label of a related record. Default "name". */
  labelField?: string;
  /** Attribute used as the stored value. Default "id". */
  valueField?: string;
  /** Allow selecting multiple related records. */
  multiple?: boolean;
  /** URL used to search related records. */
  relationSearchUrl?: string;

  /* ---- repeater ---- */
  /** Nested field definitions for a repeater row. */
  form?: Record<string, FieldSchema> | FieldSchema[];
  minItems?: number;
  maxItems?: number;
  /** Whether repeater rows can be reordered. Default true. */
  sortableItems?: boolean;

  /* ---- number ---- */
  min?: number;
  max?: number;
  step?: number;

  /* ---- fileupload ---- */
  /** Single or multiple files; "image" restricts to images. */
  mode?: string;
  /** `accept` attribute for the file input. */
  accept?: string;
  /** Max size per file in kilobytes. */
  maxSize?: number;
  /** Storage disk hint passed to the backend. */
  disk?: string;
  /** Upload endpoint. Default `/admin/upload`. */
  uploadUrl?: string;

  /* ---- custom widget ---- */
  /** Registered custom widget name (when type === "custom"). */
  widget?: string;
  /** Arbitrary extra props forwarded to the widget. */
  props?: Record<string, unknown>;

  /* ---- October CMS v1.1.12 aliases + extended field attributes ---- */
  /** October `readOnly` (canonical Quaestor uses `readonly`). */
  readOnly?: boolean;
  /** October `required` (canonical Quaestor also supports `rules: "required"`). */
  required?: boolean;
  /** October `commentAbove`. */
  commentAbove?: string;
  /** October `cssClass`. */
  cssClass?: string;
  /** October HTML `attributes`. */
  attributes?: Record<string, unknown>;
  /** Static HTML for the `html`/`markup` widget. */
  html?: string;
  /** October `size`. */
  size?: number | string;
  /** October codeeditor `language`. */
  language?: string;
  /** October partial `path` / `@vendor`. */
  path?: string;
  /** October `nameFrom`. */
  nameFrom?: string;
  /** October `emptyOption`. */
  emptyOption?: string;
  /** October repeater `prompt`. */
  prompt?: string;
  /** October `conditions`. Safe named scope or parameterized fragment; not raw HTTP SQL. */
  conditions?: string | string[] | Record<string, unknown>;
  /** October `orderBy`. */
  orderBy?: string;
  /** October `scope`. */
  scope?: string;
  /** October `format`. */
  format?: string;
  /** October `mode`; datepicker `date|datetime|time`, upload `single|multiple|image`, etc. */
  /** October list `valueFrom`. */
  valueFrom?: string;
  /** October list `select`. */
  select?: string;
  /** October list `clickable`. */
  clickable?: boolean;
  /** October `nested`. */
  nested?: boolean;
  /** October repeater `useTabs`. */
  useTabs?: boolean;
  /** October repeater `style`. */
  style?: string;
  /** October repeater `placement`. */
  placement?: string;
  /** October repeater `groups`. */
  groups?: Record<string, unknown>;
  /** October deferred binding. */
  deferredBinding?: boolean;
  /** October pivot data. */
  pivot?: Record<string, unknown>;
  /** October `@update`. */
  hiddenOnCreate?: boolean;
  /** October `@create`. */
  hiddenOnUpdate?: boolean;
  /** October `@create`. */
  createOnly?: boolean;
  /** October `@update`. */
  updateOnly?: boolean;
  /** October `@tab`. */
  tabSuffix?: boolean;
  /** Resolved tab name (October `@tab` suffix or an explicit `tab` option). */
  tab?: string;
  /** October `@vendor`. */
  vendor?: boolean;
  /** October `@...` custom suffix. */
  customSuffix?: string;
  /** Preserve unknown October keys for adapters/custom widgets. */
  [key: string]: unknown;

  /* ---- relation manager (hasMany / belongsToMany) ---- */
  /** When set, render a RelationManager affordance for this relation. */
  relationManager?: RelationManagerSchema;
}

/** A tab of form fields. Keys are field names; values are field schemas. */
export type FormFields = Record<string, FieldSchema>;

export interface FormSchema {
  /** Fields rendered before the tab area. */
  fields?: FormFields;
  /** Named tabs. Keys are tab titles. */
  tabs?: Record<string, FormFields>;
  /** Right-sidebar tabs (status, metadata). */
  secondaryTabs?: Record<string, FormFields>;
}

/* ------------------------------------------------------------------ */
/* List schema                                                         */
/* ------------------------------------------------------------------ */

export interface ColumnSchema {
  /** Column name; dot-notation for relations, e.g. "project.name". */
  name: string;
  label?: string;
  type?: ColumnType;
  sortable?: boolean;
  searchable?: boolean;
  /** Custom renderer name registered in the column renderer registry. */
  renderer?: string;
  /** Relation name when rendering a relation column. */
  relation?: string;
  /** October `invisible`. */
  invisible?: boolean;
  /** October `cssClass`. */
  cssClass?: string;
  /** October `width`. */
  width?: string;
  /** October `format`. */
  format?: string;
  /** October `valueFrom`. */
  valueFrom?: string;
  /** October `select`. */
  select?: string;
  /** October `clickable`. */
  clickable?: boolean;
  /** October `conditions`. Safe named scope; not raw HTTP SQL. */
  conditions?: string | string[] | Record<string, unknown>;
  /** October `scope`. */
  scope?: string;
  /** October `orderBy`. */
  orderBy?: string;
  /** October `order`. */
  order?: string;
  /** October `nameFrom`. */
  nameFrom?: string;
  /** October partial `path`. */
  path?: string;
  /** Currency code for `currency` columns (default USD). */
  currency?: string;
  /** Options for `selectable` columns. */
  options?: Array<SelectOption | string | number> | Record<string, string | number | SelectOption>;
  [key: string]: unknown;
}

export interface FilterSchema {
  name: string;
  label?: string;
  type: FilterType;
  /** Backing model/table for relation filters. */
  model?: string;
  labelField?: string;
  valueField?: string;
  options?: Array<SelectOption | string | number> | Record<string, string | number | SelectOption>;
  /** Label for the empty option (October `emptyOption`). */
  emptyOption?: string;
  /** Named backend scope hook. */
  scope?: string;
  /** Default value. */
  default?: unknown;
  /** October `modelClass`. */
  modelClass?: string;
  /** October `nameFrom`. */
  nameFrom?: string;
  /** October `conditions`. Safe named scope; not raw HTTP SQL. */
  conditions?: string | string[] | Record<string, unknown>;
  /** October `orderBy`. */
  orderBy?: string;
  /** October `order`. */
  order?: string;
  /** Nested filters when `type: group`. */
  filters?: FilterSchema[];
  [key: string]: unknown;
}

export interface ListSchema {
  defaultSort?: { field: string; dir: SortDir; column?: string; direction?: string; [key: string]: unknown };
  /** Default page size. October alias `recordsPerPage`. */
  perPage?: number;
  /** October `recordsPerPage`. */
  recordsPerPage?: number;
  /** October `perPageOptions`. */
  perPageOptions?: number[];
  /** Fields searched by the global search box. */
  searchable?: string[];
  columns?: ColumnSchema[];
  filters?: FilterSchema[];
  /** Bulk actions available on selected rows. Default: ["delete"]. */
  bulkActions?: Array<"delete" | (string & {})>;
  /** October `noRecordsMessage`. */
  noRecordsMessage?: string;
  /** October `recordUrl`. */
  recordUrl?: string;
  /** October `recordOnClick`. */
  recordOnClick?: string;
  /** October `showCheckboxes`. */
  showCheckboxes?: boolean;
  /** October `showSorting`. */
  showSorting?: boolean;
  /** October `showSetup`. */
  showSetup?: boolean;
  /** October `showPageNumbers`. */
  showPageNumbers?: boolean;
  /** Enable CSV import from the list toolbar. */
  importable?: boolean;
  /** Enable CSV export from the list toolbar. */
  exportable?: boolean;
  /** October `toolbar`. */
  toolbar?: unknown;
  /** October `filter`. */
  filter?: unknown;
  /** October `modelClass`. */
  modelClass?: string;
  /** October `name`. */
  name?: string;
  /** October `title`. */
  title?: string;
  /** October `context`. */
  context?: string;
  /** Enable record reordering: up/down controls and `POST {baseUrl}/reorder`. */
  reorder?: boolean;
  /** Column holding the sort value when `reorder` is on. Default `sort_order`. */
  reorderColumn?: string;
  [key: string]: unknown;
}

/* ------------------------------------------------------------------ */
/* Relation manager                                                    */
/* ------------------------------------------------------------------ */

export type RelationKind =
  | "hasMany"
  | "belongsToMany"
  | "hasOne"
  | "belongsTo"
  | "morphOne"
  | "morphMany"
  | "morphTo"
  | "morphToMany"
  | "morphedByMany"
  | "attachOne"
  | "attachMany"
  | "hasOneThrough"
  | "hasManyThrough";

export interface RelationManagerSchema {
  kind: RelationKind;
  /** Related resource name (to reuse its schema). */
  resource?: string;
  /** Related table / model. */
  model?: string;
  /** Related table for generic SQL relations. */
  relatedTable?: string;
  /** Column shown in lists / attach pickers. */
  labelField?: string;
  /** Column submitted as the related value. */
  valueField?: string;
  /** FK column: on relatedTable for hasMany, on the owner for belongsTo. */
  foreignKey?: string;
  /** Pivot table for belongsToMany / morphToMany. */
  pivotTable?: string;
  pivotForeignKey?: string;
  pivotRelatedKey?: string;
  /** Morph type base name (e.g. "commentable" -> commentable_type/commentable_id). */
  morphName?: string;
  /** Pivot fields for belongsToMany. */
  pivotFields?: FieldSchema[];
  /** Columns shown inside the manager. */
  columns?: ColumnSchema[];
  /** Whether creating new related records is allowed. Default true. */
  allowCreate?: boolean;
  /** Whether detaching is allowed. Default true. */
  allowDetach?: boolean;
}

/* ------------------------------------------------------------------ */
/* Resource schema (one YAML file)                                     */
/* ------------------------------------------------------------------ */

export interface ResourcePermissions {
  /** String permission key required to view. */
  view?: string;
  /** String permission key required to create/update/delete. */
  manage?: string;
  /** October-style: view records. */
  modelView?: string;
  /** October-style: create records. */
  modelCreate?: string;
  /** October-style: update records. */
  modelUpdate?: string;
  /** October-style: delete records. */
  modelDelete?: string;
}

/** Flash/not-found message overrides (October `customMessages`). */
export interface CustomMessages {
  notFound?: string;
  /** October `flashSave`. */
  flashSave?: string;
  /** October `flashDelete`. */
  flashDelete?: string;
  /** Quaestor/October `flashCreate`. */
  flashCreate?: string;
  /** Quaestor/October `flashUpdate`. */
  flashUpdate?: string;
  [key: string]: unknown;
}

/** Form display design (October `FormController` `design`). */
export interface FormDesign {
  displayMode?: "custom" | "basic" | "survey" | "sidebar" | "popup" | "document" | (string & {});
  horizontalMode?: boolean;
  surveyMode?: boolean;
  /** container/popup size. */
  size?: number | "auto";
  sidebarSize?: number;
  secondaryLabel?: string;
  /** warn on unsaved changes. */
  changeMonitor?: boolean;
}

/** Create/Update/Preview per-page overrides. */
export interface FormPageConfig {
  title?: string;
  redirect?: string;
  redirectClose?: string;
  /** override form fields for this page only. */
  form?: FormSchema;
  customMessages?: CustomMessages;
  design?: FormDesign;
  /** October `flashSave`. */
  flashSave?: string;
  /** October `flashDelete`. */
  flashDelete?: string;
  /** October `notFound`. */
  notFound?: string;
  /** October `close`. */
  close?: boolean;
  /** October `refresh`. */
  refresh?: boolean;
  /** October `context`. */
  context?: string;
  [key: string]: unknown;
}

export interface ResourceSchema {
  /** Unique resource key (URL segment). */
  resource: string;
  /** October `name`. */
  name?: string;
  /** Database table name. */
  table: string;
  /** October `modelClass`. */
  modelClass?: string;
  /** Human label. */
  label: string;
  /** Icon name (lucide). */
  icon?: string;
  permissions?: ResourcePermissions;
  list?: ListSchema;
  form?: FormSchema;
  /** per-page overrides. */
  create?: FormPageConfig;
  update?: FormPageConfig;
  preview?: FormPageConfig;
  /** October `defaultRedirect`. */
  defaultRedirect?: string;
  customMessages?: CustomMessages;
  design?: FormDesign;
  /** October `requiredPermissions`. */
  requiredPermissions?: string[];
  /** Preserve unknown October keys for adapters. */
  [key: string]: unknown;
  /** Navigation placement. */
  navigation?: {
    group?: string;
    order?: number;
    hidden?: boolean;
    /** Route slug override; default `/admin/{resource}`. */
    url?: string;
  };
}

/* ------------------------------------------------------------------ */
/* Navigation tree (built by SchemaLoader, Phase 2)                    */
/* ------------------------------------------------------------------ */

export type NavigationLayoutMode = "sidebar" | "top";
export type NavigationSide = "left" | "right";
export type NavigationStyle = "modern" | "classic" | "compact";

export interface NavigationBranding {
  /** App title; blank falls back to `AppLayout.title`, then `Quaestor`. */
  title?: string;
  /** Logo image URL. */
  logoUrl?: string;
  /** Logo alt text; empty when decorative beside a visible title. */
  logoAlt?: string;
  /** Brand home URL; defaults to `/`. */
  href?: string;
  /** Lucide icon name used when `logoUrl` is not set. */
  icon?: string;
}

export interface NavigationConfig {
  /** Navigation placement; default `sidebar`. */
  layout?: NavigationLayoutMode;
  /** Sidebar placement; default `left`. */
  side?: NavigationSide;
  /** Visual preset; default `classic`. */
  style?: NavigationStyle;
  /** Render nested children; default `true`. */
  tree?: boolean;
  /** Branch expand/collapse; default `true`. */
  collapsible?: boolean;
}

export interface NavigationItem {
  resource: string;
  label: string;
  /** Lucide icon name (kebab/snake/camel -> PascalCase). */
  icon?: string;
  /** Custom image icon URL; takes precedence over `icon`. */
  iconUrl?: string;
  url: string;
  /** Permission key required to see the item. */
  permission?: string;
  order?: number;
  /** Recursive nested navigation; permission checks apply at every depth. */
  children?: NavigationItem[];
}

export interface NavigationGroup {
  label: string;
  items: NavigationItem[];
  order?: number;
  /** Optional group icon (Lucide name). */
  icon?: string;
  /** Optional custom group icon image URL. */
  iconUrl?: string;
}

/* ------------------------------------------------------------------ */
/* Pagination + query                                                  */
/* ------------------------------------------------------------------ */

export interface Paginated<T> {
  data: T[];
  total: number;
  perPage: number;
  currentPage: number;
  lastPage: number;
  from?: number | null;
  to?: number | null;
}

/** Normalized list query echoed back by the backend. */
export interface ListQuery {
  page: number;
  perPage: number;
  /** Whitelisted sort field. */
  sort?: string;
  dir?: SortDir;
  search?: string;
  /** Active filter values keyed by filter name. */
  filters: Record<string, unknown>;
}

/** Free-form record. */
export type ResourceRecord = Record<string, unknown>;

/* ------------------------------------------------------------------ */
/* Inertia props                                                       */
/* ------------------------------------------------------------------ */

/**
 * Wire contract version between backend adapters and this UI build.
 *
 * Bump it whenever the Inertia shared/page props change in a way an older
 * peer cannot understand. Every adapter MUST send the same value as
 * `SharedProps.contractVersion`; the UI compares it at boot and refuses to
 * render the admin panel on a missing or mismatched value (RISK_REGISTER R21).
 */
export const CONTRACT_VERSION = 1;

export interface SharedProps {
  /**
   * Adapter/UI contract version. The UI compares it with
   * {@link CONTRACT_VERSION} at boot and shows an explicit error screen when
   * it is missing or different. Optional in the type because older adapters
   * omit it entirely; the runtime gate treats that as an error.
   */
  contractVersion?: number;
  /** Authenticated user, if any. */
  auth?: { user?: ResourceRecord | null } | null;
  /** Flash messages from the backend. */
  flash?: { success?: string; error?: string; info?: string; warning?: string };
  /** Inertia validation errors keyed by field. */
  errors?: Record<string, string | string[]>;
  /** Built navigation tree. */
  navigation?: NavigationGroup[];
  /** String permissions granted to the current user. */
  permissions?: string[];
  /** Currently active URL used for navigation matching. */
  currentUrl?: string;
  /** Navigation layout, hierarchy and visual preset. */
  navigationConfig?: NavigationConfig;
  /** Application branding shown in navigation. */
  branding?: NavigationBranding;
  /** Admin base URL (Adapter.BaseURL), e.g. `/admin`. */
  adminUrl?: string;
  /** Upload endpoint; backends may override the default `${baseUrl}/upload`. */
  uploadUrl?: string;
  /** UI locale (default `ru`). */
  locale?: string;
  /** Flat translation overrides merged over the built-in dictionary. */
  translations?: Record<string, string>;
}

/** Props for the ResourceIndex page (`GET /admin/{resource}`). */
export interface ListProps extends SharedProps {
  resource: ResourceSchema;
  records: Paginated<ResourceRecord>;
  query: ListQuery;
  /** Preloaded options for relation filters, keyed by field name. */
  relationOptions?: Record<string, SelectOption[]>;
  /** Optional breadcrumb trail. */
  breadcrumbs?: Breadcrumb[];
  /** URL base, e.g. `/admin/todos`. */
  baseUrl: string;
  /** Whether the current user may manage (create/edit/delete). */
  canManage?: boolean;
  /** Whether the current user may view. */
  canView?: boolean;
  /** Whether the current user may create records (manage + modelCreate). */
  canCreate?: boolean;
  /** Whether the current user may update records (manage + modelUpdate). */
  canUpdate?: boolean;
  /** Whether the current user may delete records (manage + modelDelete). */
  canDelete?: boolean;
}

export interface RelationManagerData {
  attached?: ResourceRecord[];
  available?: SelectOption[];
}

/** Props for the ResourceForm page (`GET .../create`, `GET .../{id}/edit`). */
export interface FormProps extends SharedProps {
  resource: ResourceSchema;
  /** Current record for edit; `null`/omitted for create. */
  record?: ResourceRecord | null;
  mode: "create" | "edit" | "preview";
  /** Inertia validation errors keyed by field. */
  errors?: Record<string, string | string[]>;
  /** Preloaded options for relation fields, keyed by field name. */
  relationOptions?: Record<string, SelectOption[]>;
  /** Preloaded data for RelationManager widgets, keyed by field/relation name. */
  relationManagers?: Record<string, RelationManagerData>;
  /** Submit URL. */
  submitUrl: string;
  /** HTTP method for submission. */
  method: "post" | "put" | "patch";
  /** URL base, e.g. `/admin/todos`. */
  baseUrl: string;
  breadcrumbs?: Breadcrumb[];
  canManage?: boolean;
  /** Whether the current user may create records. */
  canCreate?: boolean;
  /** Whether the current user may update records. */
  canUpdate?: boolean;
}

export interface Breadcrumb {
  label: string;
  url?: string;
}

/* ------------------------------------------------------------------ */
/* Builder (Phase 3) props                                             */
/* ------------------------------------------------------------------ */

/** A database column as reported by `information_schema`. */
export interface DbColumnInfo {
  name: string;
  /** Raw DB type, e.g. "varchar", "bigint", "timestamp". */
  dbType: string;
  /** Normalized widget/column type. */
  type: WidgetType;
  nullable: boolean;
  default?: string | number | null;
  primary?: boolean;
  autoIncrement?: boolean;
  length?: number | null;
  /** Enum values when dbType is enum. */
  enumValues?: string[];
}

/** A foreign key constraint. */
export interface ForeignKeyInfo {
  /** Local column. */
  column: string;
  /** Referenced table. */
  referencedTable: string;
  /** Referenced column. */
  referencedColumn: string;
  /** Constraint name. */
  name?: string;
}

/** An introspected database table. */
export interface TableInfo {
  name: string;
  columns: DbColumnInfo[];
  primaryKey?: string[];
  foreignKeys?: ForeignKeyInfo[];
}

/** A pending schema diff operation for the Database tab. */
export interface SchemaChange {
  type: "create_table" | "drop_table" | "add_column" | "drop_column" | "rename_column" | "alter_column";
  table: string;
  column?: DbColumnInfo;
  /** Previous column name for rename. */
  from?: string;
  /** New column name for rename. */
  to?: string;
}

/** Generated migration artifact returned by the backend. */
export interface MigrationArtifact {
  /** Migration name, e.g. `2026_12_03_000000_create_todos_table`. */
  name: string;
  /** Migration source code. */
  source: string;
  /** Language/framework of the source. */
  dialect: "sql" | "golang" | "php" | "rust";
}

/** Permission key generated for navigation. */
export interface PermissionKey {
  key: string;
  label: string;
  /** `view` or `manage`. */
  action: "view" | "manage";
}

/** Props for the Builder page (`GET /admin/builder`, dev only). */
export interface BuilderProps extends SharedProps {
  /** Which sub-tab to show. */
  tab?: "database" | "resource" | "navigation";
  /** Admin base URL (Adapter.BaseURL); builder API lives at `${baseUrl}/builder`. */
  baseUrl?: string;
  /** Introspected tables (Database tab). */
  tables?: TableInfo[];
  /** Currently selected table. */
  currentTable?: TableInfo;
  /** Resource being edited (Resource tab). */
  resource?: ResourceSchema;
  /** All known resources for navigation binding. */
  resources?: ResourceSchema[];
  /** Existing navigation groups. */
  navigation?: NavigationGroup[];
  /** Generated permission keys. */
  permissionKeys?: PermissionKey[];
  /** Pending changes not yet applied (Database tab). */
  pendingChanges?: SchemaChange[];
  /** Backend env check; Builder only mounts in local/development. */
  environment?: string;
}

/* ------------------------------------------------------------------ */
/* Re-exported helpers                                                 */
/* ------------------------------------------------------------------ */

/** Empty list query factory. */
export function emptyListQuery(perPage = 15): ListQuery {
  return { page: 1, perPage, filters: {} };
}
