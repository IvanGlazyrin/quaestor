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
export type FieldSpan = "left" | "right" | "full";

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
  | "date"
  | "datetime"
  | "time"
  | "email"
  | "password"
  | "hidden"
  | "repeater"
  | "relation"
  | "fileupload"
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
  | "custom"
  | (string & {});

/** Built-in filter types. */
export type FilterType =
  | "checkbox"
  | "switch"
  | "select"
  | "relation"
  | "text"
  | "date"
  | "daterange"
  | (string & {});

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
  options?: Array<SelectOption | string | number>;
  /** Backend key to resolve options dynamically. */
  optionsSource?: string;

  /* ---- relation ---- */
  /** Relation name on the model. */
  relation?: string;
  /** Backing table / model for the related records. */
  model?: string;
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
  mode?: "single" | "multiple" | "image";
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
  /** Column name; dot-notation for relations, e.g. "farm.name". */
  name: string;
  label?: string;
  type?: ColumnType;
  sortable?: boolean;
  searchable?: boolean;
  /** Custom renderer name registered in the column renderer registry. */
  renderer?: string;
  /** Relation name when rendering a relation column. */
  relation?: string;
}

export interface FilterSchema {
  name: string;
  label?: string;
  type: FilterType;
  /** Backing model/table for relation filters. */
  model?: string;
  labelField?: string;
  valueField?: string;
  options?: Array<SelectOption | string | number>;
  /** Named backend scope hook. */
  scope?: string;
  /** Default value. */
  default?: unknown;
}

export interface ListSchema {
  defaultSort?: { field: string; dir: SortDir };
  /** Default page size. */
  perPage?: number;
  /** Fields searched by the global search box. */
  searchable?: string[];
  columns?: ColumnSchema[];
  filters?: FilterSchema[];
  /** Bulk actions available on selected rows. Default: ["delete"]. */
  bulkActions?: Array<"delete" | (string & {})>;
}

/* ------------------------------------------------------------------ */
/* Relation manager                                                    */
/* ------------------------------------------------------------------ */

export type RelationKind = "hasMany" | "belongsToMany" | "hasOne" | "belongsTo";

export interface RelationManagerSchema {
  kind: RelationKind;
  /** Related resource name (to reuse its schema). */
  resource?: string;
  /** Related table / model. */
  model?: string;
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
}

export interface ResourceSchema {
  /** Unique resource key (URL segment). */
  resource: string;
  /** Database table name. */
  table: string;
  /** Human label. */
  label: string;
  /** Icon name (lucide). */
  icon?: string;
  permissions?: ResourcePermissions;
  list?: ListSchema;
  form?: FormSchema;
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

export interface NavigationItem {
  resource: string;
  label: string;
  icon?: string;
  url: string;
  /** Permission key required to see the item. */
  permission?: string;
  order?: number;
}

export interface NavigationGroup {
  label: string;
  items: NavigationItem[];
  order?: number;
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

export interface SharedProps {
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
}

/** Props for the ResourceIndex page (`GET /admin/{resource}`). */
export interface ListProps extends SharedProps {
  resource: ResourceSchema;
  records: Paginated<ResourceRecord>;
  query: ListQuery;
  /** Optional breadcrumb trail. */
  breadcrumbs?: Breadcrumb[];
  /** URL base, e.g. `/admin/sensors`. */
  baseUrl: string;
  /** Whether the current user may manage (create/edit/delete). */
  canManage?: boolean;
  /** Whether the current user may view. */
  canView?: boolean;
}

/** Props for the ResourceForm page (`GET .../create`, `GET .../{id}/edit`). */
export interface FormProps extends SharedProps {
  resource: ResourceSchema;
  /** Current record for edit; `null`/omitted for create. */
  record?: ResourceRecord | null;
  mode: "create" | "edit";
  /** Inertia validation errors keyed by field. */
  errors?: Record<string, string | string[]>;
  /** Preloaded options for relation fields, keyed by field name. */
  relationOptions?: Record<string, SelectOption[]>;
  /** Submit URL. */
  submitUrl: string;
  /** HTTP method for submission. */
  method: "post" | "put" | "patch";
  /** URL base, e.g. `/admin/sensors`. */
  baseUrl: string;
  breadcrumbs?: Breadcrumb[];
  canManage?: boolean;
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
  type:
    | "create_table"
    | "drop_table"
    | "add_column"
    | "drop_column"
    | "rename_column"
    | "alter_column";
  table: string;
  column?: DbColumnInfo;
  /** Previous column name for rename. */
  from?: string;
  /** New column name for rename. */
  to?: string;
}

/** Generated migration artifact returned by the backend. */
export interface MigrationArtifact {
  /** Migration name, e.g. `2026_12_03_000000_create_sensors_table`. */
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
