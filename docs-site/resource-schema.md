---
title: Resource schema reference
keywords: October CMS fields.yaml, admin resource YAML schema, list form schema,
  CRUD YAML
description: Complete reference for admin/resources YAML - top-level keys, list
  and form schemas, navigation and permissions.
---

# Resource schema

One file per resource: `admin/resources/{name}.yaml`. It is the single source
of truth - nothing about it is stored in the database.

## Top-level keys

| Key                             | Required | Meaning                                                                     |
| ------------------------------- | -------- | --------------------------------------------------------------------------- |
| `resource`                      | ✅       | unique resource key / URL segment (`^[a-z][a-z0-9_]*$`)                     |
| `table`                         | ✅       | database table                                                              |
| `label`                         | ✅       | human label                                                                 |
| `icon`                          | -        | menu icon name                                                              |
| `permissions`                   | -        | `view`, `manage`, `modelView`, `modelCreate`, `modelUpdate`, `modelDelete`  |
| `navigation`                    | -        | `group`, `order`, `hidden`, `url`                                           |
| `list`                          | -        | list schema (see below)                                                     |
| `form`                          | -        | form schema (see below)                                                     |
| `name`                          | -        | alternate resource name (October)                                           |
| `modelClass`                    | -        | model class name (October)                                                  |
| `requiredPermissions`           | -        | October permission list                                                     |
| `customMessages`                | -        | `notFound`, `flashSave`, `flashCreate`, `flashUpdate`, `flashDelete`        |
| `create` / `update` / `preview` | -        | per-page overrides (`title`, `redirect`, `redirectClose`, `flashSave`, ...) |
| `defaultRedirect`               | -        | redirect after save                                                         |
| `design`                        | -        | October form design (`displayMode`, `size`, `sidebarSize`, ...)             |

## `list`

| Key                                                                                                                                                                        | Meaning                                                                                                                                                                                            |
| -------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `columns`                                                                                                                                                                  | `{ name, label, type, sortable, searchable, renderer, relation, invisible, cssClass, width, format, currency, options, valueFrom, select, clickable }` - `name` may be a dot-path (`project.name`) |
| `filters`                                                                                                                                                                  | `{ name, label, type, model, labelField, valueField, options, emptyOption, scope, default, modelClass, filters }` - sequence or October map; `group` nests `filters`                               |
| `searchable`                                                                                                                                                               | columns searched by the search box                                                                                                                                                                 |
| `defaultSort`                                                                                                                                                              | `{ field, dir }` (or October `{ column, direction }`)                                                                                                                                              |
| `perPage`                                                                                                                                                                  | rows per page (or October `recordsPerPage`); server cap is 500                                                                                                                                     |
| `bulkActions`                                                                                                                                                              | extra toolbar actions                                                                                                                                                                              |
| `importable`, `exportable`                                                                                                                                                 | enable CSV import/export in the list toolbar                                                                                                                                                       |
| `reorder`, `reorderColumn`                                                                                                                                                 | up/down record reordering and the sort column it writes (default `sort_order`); the controls need `manage` + `modelUpdate` and a list sorted by that column                                        |
| `recordsPerPage`, `perPageOptions`, `noRecordsMessage`, `recordUrl`, `recordOnClick`, `showCheckboxes`, `showSorting`, `showSetup`, `showPageNumbers`, `toolbar`, `filter` | October-compatible list options                                                                                                                                                                    |

## `form`

| Key             | Meaning                          |
| --------------- | -------------------------------- |
| `fields`        | map of field name → field schema |
| `tabs`          | map of tab title → field map     |
| `secondaryTabs` | right-sidebar tabs               |

Field schema options are documented on the [Widgets](/widgets) page. An
`options` map (`value: label`) keeps the order written in the YAML - the order
October uses - in every adapter, Go included; options are never re-sorted
alphabetically. A `section` field with `collapsible: true` groups the following
fields into a collapsible accordion block (see [Widgets](/widgets)).

### Read-only fields on save

Read-only fields never accept HTTP values: the adapter drops them from the
payload on create and update. On create it writes the field's schema `default`
server-side, and read-only values set by form hooks are saved on create and
update. Before a default is written, the SQL repository checks that the field
is a real column of the table; a custom `Repository` that does not implement
`ColumnChecker` cannot answer that, so the adapter trusts the schema - a
read-only `default` on a virtual (non-column) field would then reach the
INSERT and fail there.

## Contract-only keys

The shared contract (`spec/inertia-contract.ts` + JSON Schema) is broader than
what the Go adapter and the bundled UI implement today. The keys below are
accepted (and validated), but have no effect in the Go+UI stack; other adapters
or custom UI code may use them.

### Resource and pages

- `design` on the resource and on `create` / `update` / `preview`.
- `title` and `flashSave` on `create` / `update` / `preview` (only
  `preview.form` and the redirects are applied).
- `customMessages.flashSave` is an exception: when `flashCreate` /
  `flashUpdate` are unset, the Go adapter uses it for them (October
  compatibility; the specific keys win). The other messages are used directly.

### List

- `showSetup`, `showPageNumbers`, `toolbar` and `filter` (only
  `showCheckboxes` and `showSorting` are rendered).
- `bulkActions`: the bundled UI only runs `delete`.
- Columns: `valueFrom`, `select`, `clickable`, `conditions`, `scope`,
  `orderBy` and `order`.
- Filters: `default`, `scope`, `conditions`, `orderBy`, `order` and
  `modelClass`.

### Form fields

- `sortableItems` and `comment` are ignored by the Go adapter (it does not
  decode them), but the UI uses them when they reach it: `sortableItems`
  toggles repeater reordering, and `comment` is shown by the checkbox,
  section, hint and collapsible-section widgets.
- `commentAbove`, `optionsSource`, `conditions`, `orderBy`, `scope`, `size`
  and `nested` are not rendered by the UI.
- The JSON Schema also accepts October field attributes that the Go adapter
  does not decode at all (`useTabs`, `style`, `placement`, `groups`,
  `deferredBinding`, `pivot`, `relationSearchUrl`); they are ignored too.

## Annotated example

```yaml
resource: todos
table: todos
label: Todos
icon: check-square
navigation: { group: Work, order: 10 }
permissions: { view: todos.todos.view, manage: todos.todos.manage }
modelClass: app.models.Todo
customMessages: { flashCreate: Created, flashUpdate: Updated, flashDelete: Deleted, notFound: Not found }

list:
  defaultSort: { field: created_at, dir: desc }
  perPage: 20
  searchable: [title, description]
  columns:
    - { name: id, label: ID, type: number, sortable: true }
    - { name: title, label: Title, type: text, sortable: true }
    - { name: is_done, label: Done, type: switch }
  filters:
    - { name: is_done, label: Only done, type: checkbox }

form:
  fields:
    title: { label: Title, type: text, span: full, rules: "required|max:255" }
    is_done: { label: Done, type: switch, default: false }
  tabs:
    Details:
      description: { label: Description, type: textarea }
  secondaryTabs:
    Metadata:
      created_at: { label: Created at, type: datetime, readonly: true }
```

## Field names and spans

- Field names are column names; `@update`, `@create`, `@tab`, `@vendor` and
  `@...` suffixes are supported (see [October compatibility](/october-compatibility)).
- `span` is `left`, `right`, `full`, `adaptive` or `auto`.

## Validation

The Go adapter validates every file on load (`SchemaLoader.Load`):

- table/column/relation identifiers must be valid SQL identifiers;
- relation managers must declare the metadata required by their kind.

`list.reorderColumn` is validated as an identifier at load; whether it is a
real column of the table is checked by the adapter on the first reorder
request (the schema loader is database-agnostic and has no `ColumnChecker`).

The Go adapter decodes into typed structs, so keys it does not know are
ignored (in dev mode the loader logs a warning for each); `spec/resource.schema.json`
is the complete contract and the source of truth for what a file may contain.

The JSON Schema itself is `spec/resource.schema.json` (draft 2020-12).
